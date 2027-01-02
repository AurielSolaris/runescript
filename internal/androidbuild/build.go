// Package androidbuild packages independently generated Android DEX.
package androidbuild

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/AurielSolaris/runescript/internal/archiveio"
)

const Launcher = "runescript.generated.RuneActivity"

type Options struct {
	SDK, BuildTools, AppID, Label, Resources, Assets, KeyStore string
	Release                                                    bool
	KeyAlias, VersionName                                      string
	VersionCode                                                uint
	NDK, JNIABIs                                               string
	JNISources, JNISymbols                                     []string
	Internet                                                   bool
}

var appID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)

// Build produces a signed APK. SDK tools handle binary resources,
// alignment and signing; the DEX never passes through a classfile compiler.
func Build(dex [][]byte, output string, opts Options) error {
	if !appID.MatchString(opts.AppID) {
		return fmt.Errorf("invalid Android application ID %q", opts.AppID)
	}
	home, _ := os.UserHomeDir()
	if opts.SDK == "" {
		opts.SDK = os.Getenv("ANDROID_HOME")
	}
	if opts.SDK == "" {
		opts.SDK = os.Getenv("ANDROID_SDK_ROOT")
	}
	if opts.SDK == "" {
		opts.SDK = filepath.Join(home, "Android", "Sdk")
	}
	if opts.VersionCode == 0 || opts.VersionCode > 2147483647 || opts.VersionName == "" {
		return fmt.Errorf("Android app version requires a positive 32-bit code and a nonempty name")
	}
	signingArgs := []string{"--ks-key-alias", "androiddebugkey", "--ks-pass", "pass:android", "--key-pass", "pass:android"}
	if opts.Release {
		if opts.KeyStore == "" || opts.KeyAlias == "" {
			return fmt.Errorf("--android-release requires --android-keystore and --android-key-alias")
		}
		if opts.KeyAlias == "androiddebugkey" {
			return fmt.Errorf("--android-release requires a release key alias")
		}
		if os.Getenv("RUNESCRIPT_ANDROID_KS_PASS") == "" {
			return fmt.Errorf("--android-release requires RUNESCRIPT_ANDROID_KS_PASS")
		}
		signingArgs = []string{"--ks-key-alias", opts.KeyAlias, "--ks-pass", "env:RUNESCRIPT_ANDROID_KS_PASS"}
		if os.Getenv("RUNESCRIPT_ANDROID_KEY_PASS") != "" {
			signingArgs = append(signingArgs, "--key-pass", "env:RUNESCRIPT_ANDROID_KEY_PASS")
		}
	} else {
		if opts.KeyAlias != "" {
			return fmt.Errorf("--android-key-alias requires --android-release")
		}
		if opts.KeyStore == "" {
			opts.KeyStore = filepath.Join(home, ".android", "debug.keystore")
		}
	}
	if opts.Label == "" {
		opts.Label = opts.AppID
	}

	work, err := os.MkdirTemp(filepath.Dir(output), ".runescript-apk-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	bt := filepath.Join(opts.SDK, "build-tools", opts.BuildTools)
	platform := filepath.Join(opts.SDK, "platforms", "android-36", "android.jar")
	if _, err := os.Stat(platform); err != nil {
		return fmt.Errorf("Android SDK Platform 36: %w", err)
	}
	cmd := func(tool string, args ...string) error {
		out, err := exec.Command(filepath.Join(bt, tool), args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s: %w\n%s", tool, err, strings.TrimSpace(string(out)))
		}
		return nil
	}

	libraries, err := compileJNI(work, opts)
	if err != nil {
		return err
	}
	nativeAttributes := ""
	if len(libraries) != 0 {
		nativeAttributes = ` android:extractNativeLibs="false"`
	}
	var label, version strings.Builder
	if err := xml.EscapeText(&label, []byte(opts.Label)); err != nil {
		return err
	}
	if err := xml.EscapeText(&version, []byte(opts.VersionName)); err != nil {
		return err
	}
	permissions := ""
	if opts.Internet {
		permissions = "\n<uses-permission android:name=\"android.permission.INTERNET\"/>"
	}
	manifest := fmt.Sprintf(`<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="%s" android:versionCode="%d" android:versionName="%s">
<uses-sdk android:minSdkVersion="23" android:targetSdkVersion="36"/>%s
<application android:label="%s" android:debuggable="%t" android:allowBackup="false"%s>
<activity android:name="%s" android:exported="true" android:enableOnBackInvokedCallback="false" android:theme="@android:style/Theme.Material.Light.NoActionBar" android:windowSoftInputMode="adjustResize">
<intent-filter><action android:name="android.intent.action.MAIN"/><category android:name="android.intent.category.LAUNCHER"/></intent-filter>
</activity></application></manifest>`, opts.AppID, opts.VersionCode, version.String(), permissions, label.String(), !opts.Release, nativeAttributes, Launcher)
	manifestPath := filepath.Join(work, "AndroidManifest.xml")
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o600); err != nil {
		return err
	}
	resourceAPK := filepath.Join(work, "resources.apk")
	link := []string{"link", "-I", platform, "--manifest", manifestPath, "-o", resourceAPK}
	if opts.Assets != "" {
		link = append(link, "-A", opts.Assets)
	}
	if opts.Resources != "" {
		res := filepath.Join(work, "compiled.zip")
		if err := cmd("aapt2", "compile", "--dir", opts.Resources, "-o", res); err != nil {
			return err
		}
		link = append(link, res)
	}
	if err := cmd("aapt2", link...); err != nil {
		return err
	}
	unsigned, aligned, signed := filepath.Join(work, "unsigned.apk"), filepath.Join(work, "aligned.apk"), filepath.Join(work, "signed.apk")
	if err := addCode(resourceAPK, unsigned, dex, libraries); err != nil {
		return err
	}
	if err := cmd("zipalign", "-P", "16", "-f", "4", unsigned, aligned); err != nil {
		return err
	}
	if _, err := os.Stat(opts.KeyStore); err != nil {
		return fmt.Errorf("Android keystore: %w", err)
	}
	args := append([]string{"sign", "--ks", opts.KeyStore}, signingArgs...)
	args = append(args, "--v4-signing-enabled", "false", "--out", signed, aligned)
	if err := cmd("apksigner", args...); err != nil {
		return err
	}
	if err := cmd("apksigner", "verify", signed); err != nil {
		return err
	}
	if err := cmd("zipalign", "-c", "-P", "16", "4", signed); err != nil {
		return err
	}
	return os.Rename(signed, output)
}
func addCode(resources, output string, dex [][]byte, libraries []nativeLibrary) (err error) {
	if len(dex) == 0 {
		return fmt.Errorf("APK requires at least one DEX image")
	}
	input, err := zip.OpenReader(resources)
	if err != nil {
		return err
	}
	defer input.Close()
	f, err := os.Create(output)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	out := archiveio.NewZIP(f)
	for _, entry := range input.File {
		if err := out.Copy(entry); err != nil {
			return err
		}
	}
	for i, image := range dex {
		name := "classes.dex"
		if i != 0 {
			name = fmt.Sprintf("classes%d.dex", i+1)
		}
		if err := out.Add(name, zip.Deflate, image); err != nil {
			return err
		}
	}
	for _, library := range libraries {
		if err := out.Add(library.archivePath, zip.Store, library.data); err != nil {
			return err
		}
	}
	return out.Close()
}

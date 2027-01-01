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
}

var appID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)

// Build produces a signed debug APK. SDK tools handle binary resources,
// alignment and signing; the DEX never passes through a classfile compiler.
func Build(dex []byte, output string, opts Options) error {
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
	if opts.KeyStore == "" {
		opts.KeyStore = filepath.Join(home, ".android", "debug.keystore")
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

	var label strings.Builder
	if err := xml.EscapeText(&label, []byte(opts.Label)); err != nil {
		return err
	}
	manifest := fmt.Sprintf(`<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="%s" android:versionCode="1" android:versionName="1">
<uses-sdk android:minSdkVersion="23" android:targetSdkVersion="36"/>
<application android:label="%s" android:debuggable="true" android:allowBackup="false">
<activity android:name="%s" android:exported="true" android:enableOnBackInvokedCallback="false">
<intent-filter><action android:name="android.intent.action.MAIN"/><category android:name="android.intent.category.LAUNCHER"/></intent-filter>
</activity></application></manifest>`, opts.AppID, label.String(), Launcher)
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
	if err := addDEX(resourceAPK, unsigned, dex); err != nil {
		return err
	}
	if err := cmd("zipalign", "-P", "16", "-f", "4", unsigned, aligned); err != nil {
		return err
	}
	if _, err := os.Stat(opts.KeyStore); err != nil {
		return fmt.Errorf("Android debug keystore: %w (use --android-keystore or generate one with Android Studio)", err)
	}
	if err := cmd("apksigner", "sign", "--ks", opts.KeyStore, "--ks-key-alias", "androiddebugkey",
		"--ks-pass", "pass:android", "--key-pass", "pass:android", "--v4-signing-enabled", "false", "--out", signed, aligned); err != nil {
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
func addDEX(resources, output string, dex []byte) (err error) {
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
	if err := out.Add("classes.dex", zip.Deflate, dex); err != nil {
		return err
	}
	return out.Close()
}

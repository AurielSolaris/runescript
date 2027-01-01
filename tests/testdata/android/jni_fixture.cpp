#include <jni.h>

extern "C" JNIEXPORT jstring JNICALL
Java_runescript_generated_JniBridge_textEcho(JNIEnv* env, jclass, jstring input) {
    return static_cast<jstring>(env->NewLocalRef(input));
}

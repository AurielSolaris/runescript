#include <jni.h>

extern "C" JNIEXPORT jstring JNICALL
Java_runescript_generated_JniBridge_textEcho(JNIEnv* env, jclass, jstring input) {
    return static_cast<jstring>(env->NewLocalRef(input));
}

extern "C" JNIEXPORT jlong JNICALL
Java_runescript_generated_JniBridge_handleTextMeasure(JNIEnv* env, jclass, jlong handle, jstring value) {
    return handle + env->GetStringLength(value);
}

extern "C" JNIEXPORT jstring JNICALL
Java_runescript_generated_JniBridge_readHandleLookup(JNIEnv* env, jclass, jlong handle) {
    constexpr jchar sample[] = {0x00e9, 0xd83d, 0xde42};
    if (handle == 4294967300LL) return env->NewString(sample, 3);
    return nullptr;
}

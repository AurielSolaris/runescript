#include <jni.h>

JNIEXPORT jlong JNICALL
Java_runescript_generated_JniBridge_longDifference(JNIEnv* env, jclass bridge, jlong a, jlong b) {
    (void)env;
    (void)bridge;
    return a - b;
}

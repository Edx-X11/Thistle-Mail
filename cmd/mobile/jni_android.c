// What Java calls. (Core.java)
#include <jni.h>
#include <stdlib.h>
#include "_cgo_export.h"

static jstring give(JNIEnv *e, char *s) {
	// Java's own "UTF-8" isn't quite UTF-8, so go through bytes
	jsize n = 0;
	while (s[n]) n++;
	jbyteArray b = (*e)->NewByteArray(e, n);
	(*e)->SetByteArrayRegion(e, b, 0, n, (jbyte *)s);
	TMFree(s);
	jclass c = (*e)->FindClass(e, "java/lang/String");
	return (*e)->NewObject(e, c, (*e)->GetMethodID(e, c, "<init>", "([BLjava/lang/String;)V"), b, (*e)->NewStringUTF(e, "UTF-8"));
}

JNIEXPORT jstring JNICALL Java_xyz_etworks_thistle_mail_Core_start(JNIEnv *e, jclass c, jstring dir, jstring key, jstring platform) {
	const char *d = (*e)->GetStringUTFChars(e, dir, 0), *k = (*e)->GetStringUTFChars(e, key, 0), *p = (*e)->GetStringUTFChars(e, platform, 0);
	char *r = TMStart((char *)d, (char *)k, (char *)p);
	(*e)->ReleaseStringUTFChars(e, dir, d);
	(*e)->ReleaseStringUTFChars(e, key, k);
	(*e)->ReleaseStringUTFChars(e, platform, p);
	return give(e, r);
}
JNIEXPORT jstring JNICALL Java_xyz_etworks_thistle_mail_Core_wake(JNIEnv *e, jclass c) { return give(e, TMWake()); }
JNIEXPORT jstring JNICALL Java_xyz_etworks_thistle_mail_Core_check(JNIEnv *e, jclass c) { return give(e, TMCheck()); }
JNIEXPORT void JNICALL Java_xyz_etworks_thistle_mail_Core_mailto(JNIEnv *e, jclass c, jstring link) {
	const char *l = (*e)->GetStringUTFChars(e, link, 0);
	TMMailto((char *)l);
	(*e)->ReleaseStringUTFChars(e, link, l);
}

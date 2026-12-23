#pragma once

#include <stdbool.h>
#include <openssl/crypto.h>
#include <openssl/evp.h>
#include <openssl/rand.h>

#if OPENSSL_VERSION_MAJOR < 3
#error Rune libc crypto requires OpenSSL 3 or later
#endif

enum { RUNE_GCM_NONCE_SIZE = 12, RUNE_GCM_TAG_SIZE = 16 };

static inline bool rune_crypto_random(unsigned char *out, size_t length) {
    return !length || RAND_bytes_ex(NULL, out, length, 0) == 1;
}

static inline bool rune_crypto_sha(bool sha512, const unsigned char *data, size_t length, unsigned char *out) {
    return EVP_Q_digest(NULL, sha512 ? "SHA512" : "SHA256", NULL, data, length, out, NULL) == 1;
}

static inline bool rune_crypto_hmac(const unsigned char *key, size_t key_size, const unsigned char *data,
                                    size_t size, unsigned char out[32]) {
    return EVP_Q_mac(NULL, "HMAC", NULL, "SHA256", NULL, key, key_size, data, size, out, 32, NULL) != NULL;
}

// The caller validates the key size and bounds both input lengths by INT_MAX.
// GCM preserves the input length. Decryption output is valid only on success.
static inline bool rune_crypto_gcm(bool seal, const unsigned char *key, size_t key_size,
                                   const unsigned char *nonce, const unsigned char *aad, int aad_size,
                                   const unsigned char *input, int size, unsigned char *out,
                                   unsigned char tag[RUNE_GCM_TAG_SIZE]) {
    const EVP_CIPHER *cipher = key_size == 16 ? EVP_aes_128_gcm() :
                               key_size == 24 ? EVP_aes_192_gcm() : EVP_aes_256_gcm();
    EVP_CIPHER_CTX *ctx = EVP_CIPHER_CTX_new();
    int written = 0, final_size = 0;
    unsigned char final[EVP_MAX_BLOCK_LENGTH];
    bool ok = ctx &&
        EVP_CipherInit_ex(ctx, cipher, NULL, key, nonce, seal) == 1 &&
        (!aad_size || EVP_CipherUpdate(ctx, NULL, &written, aad, aad_size) == 1) &&
        (!size || (EVP_CipherUpdate(ctx, out, &written, input, size) == 1 && written == size)) &&
        (seal || EVP_CIPHER_CTX_ctrl(ctx, EVP_CTRL_GCM_SET_TAG, RUNE_GCM_TAG_SIZE, tag) == 1) &&
        EVP_CipherFinal_ex(ctx, final, &final_size) == 1 && final_size == 0 &&
        (!seal || EVP_CIPHER_CTX_ctrl(ctx, EVP_CTRL_GCM_GET_TAG, RUNE_GCM_TAG_SIZE, tag) == 1);
    EVP_CIPHER_CTX_free(ctx);
    return ok;
}

#include <limits.h>
#include "libc/linux/crypto.h"

typedef struct {
    const unsigned char *data;
    Bytes *copy;
    size_t size;
} CryptoInput;

static bool crypto_input(CryptoInput *input, const Slot value, const Site *null_site) {
    Array *array = (Array *)(uintptr_t)value;
    input->size = array->size;
    if (!array->size) {
        input->data = (const unsigned char *)"";
        return true;
    }
    if (array->layout == SLOT_BYTE) {
        input->data = (const unsigned char *)array->items;
        return true;
    }

    // A nullable element can leave the array in its wider storage layout.
    input->copy = bytes(array->size);
    input->data = input->copy->data;
    for (size_t i = 0; i < array->size; i++) {
        Slot element = array_load(array, i);
        if (element == (Slot)INT64_MIN) {
            fail(null_site, "operation requires a non-null value");
            return false;
        }
        input->copy->data[i] = (unsigned char)element;
    }
    return true;
}

static Slot crypto_fail(const Site *site, size_t kind, const char *message) {
    fail(site, message);
    rs_pending->kind = kind;
    return 0;
}

static Slot crypto_gcm(int operation, const CryptoInput *args, const Site *site) {
    CryptoInput key = args[0], input = args[1], aad = args[2];
    bool seal = operation == CRYPTO_SEAL;
    const size_t overhead = RUNE_GCM_NONCE_SIZE + RUNE_GCM_TAG_SIZE;
    if (key.size != 16 && key.size != 24 && key.size != 32)
        return crypto_fail(site, 3, "AES key must be 16, 24, or 32 bytes");
    if (!seal && input.size < overhead)
        return fail(site, "ciphertext authentication failed");
    size_t size = seal ? input.size : input.size - overhead;
    if (size > INT_MAX || aad.size > INT_MAX)
        return crypto_fail(site, 1, "AES-GCM input is too large");

    Array *result = array_new(seal ? size + overhead : size, SLOT_BYTE);
    unsigned char *out = (unsigned char *)result->items;
    if (seal) {
        // Match Go's NewGCMWithRandomNonce framing: nonce, ciphertext, tag.
        if (!rune_crypto_random(out, RUNE_GCM_NONCE_SIZE) ||
            !rune_crypto_gcm(true, key.data, key.size, out, aad.data, (int)aad.size,
                             input.data, (int)size, out + RUNE_GCM_NONCE_SIZE,
                             out + RUNE_GCM_NONCE_SIZE + size))
            return fail(site, "cannot encrypt with AES-GCM");
    } else {
        unsigned char tag[RUNE_GCM_TAG_SIZE];
        rune_memcpy(tag, input.data + RUNE_GCM_NONCE_SIZE + size, sizeof(tag));
        if (!rune_crypto_gcm(false, key.data, key.size, input.data, aad.data, (int)aad.size,
                             input.data + RUNE_GCM_NONCE_SIZE, (int)size, out, tag)) {
            if (size)
                OPENSSL_cleanse(out, size);
            return fail(site, "ciphertext authentication failed");
        }
    }
    return (uintptr_t)result;
}

static Slot crypto_array_call(int operation, const CryptoInput *args, const Site *site) {
    switch (operation) {
    case CRYPTO_SHA256: case CRYPTO_SHA512: {
        bool sha512 = operation == CRYPTO_SHA512;
        Array *result = array_new(sha512 ? 64 : 32, SLOT_BYTE);
        if (!rune_crypto_sha(sha512, args[0].data, args[0].size, (unsigned char *)result->items))
            return fail(site, "cannot compute digest");
        return (uintptr_t)result;
    }
    case CRYPTO_HMAC: case CRYPTO_VERIFY_HMAC: {
        unsigned char tag[32];
        if (!rune_crypto_hmac(args[0].data, args[0].size, args[1].data, args[1].size, tag))
            return fail(site, "cannot compute HMAC");
        if (operation == CRYPTO_VERIFY_HMAC)
            return args[2].size == sizeof(tag) && CRYPTO_memcmp(tag, args[2].data, sizeof(tag)) == 0;
        Array *result = array_new(sizeof(tag), SLOT_BYTE);
        rune_memcpy(result->items, tag, sizeof(tag));
        return (uintptr_t)result;
    }
    case CRYPTO_SEAL: case CRYPTO_OPEN:
        return crypto_gcm(operation, args, site);
    }
    abort();
}

static Slot crypto_host(int operation, Slot *stack, size_t count, const Site *site, const Site *null_site) {
    if (operation == CRYPTO_RANDOM_BYTES) {
        int64_t length = (int64_t)stack[0];
        if (length < 0)
            return crypto_fail(site, 1, "byte count must be nonnegative");
        Array *result = array_new((size_t)length, SLOT_BYTE);
        if (!rune_crypto_random((unsigned char *)result->items, (size_t)length))
            return fail(site, "cannot generate random bytes");
        return (uintptr_t)result;
    }
    if (operation == CRYPTO_RANDOM_TEXT) {
        // Choose 26 independent symbols, providing 130 bits of randomness.
        static const unsigned char alphabet[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
        Bytes *result = bytes(26);
        if (!rune_crypto_random(result->data, result->size))
            return fail(site, "cannot generate random bytes");
        for (size_t i = 0; i < result->size; i++)
            result->data[i] = alphabet[result->data[i] & 31];
        return (uintptr_t)result;
    }
    CryptoInput args[3] = {0};
    size_t index = 0;
    while (index < count && crypto_input(&args[index], stack[count - 1 - index], null_site))
        index++;
    Slot result = index == count ? crypto_array_call(operation, args, site) : 0;
    for (size_t i = 0; i < count; i++) {
        if (args[i].copy)
            OPENSSL_cleanse(args[i].copy->data, args[i].size);
    }
    return result;
}

#pragma once
#include <stdint.h>
#if defined(__AVX2__) || defined(__AVX512BW__)
#include <immintrin.h>
#else
#include <emmintrin.h>
#endif

// Each load is unaligned and wholly contained in the requested range.
// A bit in the result corresponds to one byte in address order.
#if defined(__AVX512BW__)
typedef __m512i rune_pack;
typedef uint64_t rune_mask;
#define RUNE_ALL UINT64_MAX
#define rune_load(p) _mm512_loadu_si512(p)
#define rune_splat(x) _mm512_set1_epi8((char)(x))
#define rune_equal(a,b) _mm512_cmpeq_epi8_mask(a,b)
#elif defined(__AVX2__)
typedef __m256i rune_pack;
typedef uint32_t rune_mask;
#define RUNE_ALL UINT32_MAX
#define rune_load(p) _mm256_loadu_si256((const __m256i *)(p))
#define rune_splat(x) _mm256_set1_epi8((char)(x))
#define rune_equal(a,b) ((uint32_t)_mm256_movemask_epi8(_mm256_cmpeq_epi8(a,b)))
#else
typedef __m128i rune_pack;
typedef uint32_t rune_mask;
#define RUNE_ALL UINT16_MAX
#define rune_load(p) _mm_loadu_si128((const __m128i *)(p))
#define rune_splat(x) _mm_set1_epi8((char)(x))
#define rune_equal(a,b) ((uint32_t)_mm_movemask_epi8(_mm_cmpeq_epi8(a,b)))
#endif

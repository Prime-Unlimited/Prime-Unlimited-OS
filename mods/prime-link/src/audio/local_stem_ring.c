#include "local_stem_ring.h"

#include <stddef.h>
#include <string.h>

_Static_assert(offsetof(struct prime_link_stem_ring, active) == 20, "active ABI");
_Static_assert(offsetof(struct prime_link_stem_ring, write_seq) == 24, "sequence ABI");
_Static_assert(offsetof(struct prime_link_stem_ring, block_seq) == 32, "block ABI");
_Static_assert(offsetof(struct prime_link_stem_ring, guard) == 40, "guard ABI");
_Static_assert(offsetof(struct prime_link_stem_ring, engine_generation) == 48, "generation ABI");
_Static_assert(offsetof(struct prime_link_stem_ring, pcm) == 64, "PCM ABI");
_Static_assert(offsetof(struct prime_link_stem_ring, faulted) == 56, "fault ABI");

static int fail(struct prime_link_stem_ring *ring) {
    atomic_store_explicit(&ring->active, 0, memory_order_release);
    atomic_store_explicit(&ring->faulted, 1, memory_order_release);
    return 0;
}

void prime_link_stem_ring_init(struct prime_link_stem_ring *ring) {
    if (ring == NULL) return;
    memset(ring, 0, sizeof(*ring));
    memcpy(ring->magic, "PLS1", 4);
    ring->version = 1;
    ring->channels = 2;
    ring->rate = 44100;
    ring->frame_bytes = 8;
    ring->capacity = PRIME_LINK_STEM_CAPACITY;
}

void prime_link_stem_ring_deactivate(struct prime_link_stem_ring *ring) {
    if (ring != NULL) atomic_store_explicit(&ring->active, 0, memory_order_release);
}

int prime_link_stem_ring_publish_at(struct prime_link_stem_ring *ring,
                                    const struct observer_record *observer,
                                    const struct prime_link_stem_gate *gate,
                                    uint64_t target) {
    if (ring == NULL) return 0;
    if (atomic_load_explicit(&ring->faulted, memory_order_acquire)) return 0;
    if (memcmp(ring->magic, "PLS1", 4) != 0 || ring->version != 1 ||
        ring->channels != 2 || ring->rate != 44100 || ring->frame_bytes != 8 ||
        ring->capacity != PRIME_LINK_STEM_CAPACITY || observer == NULL || gate == NULL ||
        gate->engine_generation == 0 || gate->excluded_channel_identity == 0 ||
        gate->engine_generation != observer->engine_generation) {
        return fail(ring);
    }
    int32_t block[PRIME_LINK_PCM_FRAMES * 2];
    uint64_t sequence = 0;
    int observed = target ? prime_link_observer_local_stem_at(observer, gate,
                                                               target, block, &sequence) :
                            prime_link_observer_local_stem(observer, gate,
                                                            block, &sequence);
    if (!observed || (target && sequence != target)) {
        return fail(ring);
    }
    uint64_t previous = atomic_load_explicit(&ring->block_seq, memory_order_acquire);
    if (previous != 0 && (sequence != previous + 1 ||
        atomic_load_explicit(&ring->engine_generation, memory_order_acquire) !=
            gate->engine_generation)) {
        return fail(ring);
    }
    uint64_t guard = atomic_load_explicit(&ring->guard, memory_order_acquire);
    if (guard & 1u || !atomic_compare_exchange_strong_explicit(&ring->guard, &guard,
            guard + 1, memory_order_acq_rel, memory_order_relaxed)) {
        return fail(ring);
    }
    uint64_t start = atomic_load_explicit(&ring->write_seq, memory_order_relaxed);
    uint32_t offset = (uint32_t)(start & (PRIME_LINK_STEM_CAPACITY - 1u));
    uint32_t first = PRIME_LINK_STEM_CAPACITY - offset;
    if (first > PRIME_LINK_PCM_FRAMES) first = PRIME_LINK_PCM_FRAMES;
    memcpy(&ring->pcm[offset * 2], block, first * 2 * sizeof(int32_t));
    if (first < PRIME_LINK_PCM_FRAMES)
        memcpy(ring->pcm, &block[first * 2],
               (PRIME_LINK_PCM_FRAMES - first) * 2 * sizeof(int32_t));
    atomic_store_explicit(&ring->engine_generation, gate->engine_generation,
                          memory_order_release);
    atomic_store_explicit(&ring->block_seq, sequence, memory_order_release);
    atomic_store_explicit(&ring->write_seq, start + PRIME_LINK_PCM_FRAMES,
                          memory_order_release);
    atomic_store_explicit(&ring->guard, guard + 2, memory_order_release);
    atomic_store_explicit(&ring->active, 1, memory_order_release);
    return 1;
}

int prime_link_stem_ring_publish(struct prime_link_stem_ring *ring,
                                 const struct observer_record *observer,
                                 const struct prime_link_stem_gate *gate) {
    return prime_link_stem_ring_publish_at(ring, observer, gate, 0);
}

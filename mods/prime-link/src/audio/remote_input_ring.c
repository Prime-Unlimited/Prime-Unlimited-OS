#include "remote_input_ring.h"

#include <string.h>

static int valid(const struct prime_link_remote_ring *ring) {
    return ring != 0 && memcmp(ring->magic, "PLR1", 4) == 0 &&
           ring->version == 1 && ring->rate == 44100 &&
           ring->channels == 2 && ring->capacity == PRIME_LINK_REMOTE_CAPACITY;
}

void prime_link_remote_ring_init(struct prime_link_remote_ring *ring) {
    if (ring == 0) return;
    memset(ring, 0, sizeof(*ring));
    memcpy(ring->magic, "PLR1", 4);
    ring->version = 1;
    ring->rate = 44100;
    ring->channels = 2;
    ring->capacity = PRIME_LINK_REMOTE_CAPACITY;
}

int prime_link_remote_ring_write(struct prime_link_remote_ring *ring,
                                 const int32_t *stereo, uint32_t frames) {
    if (!valid(ring) || stereo == 0 || frames == 0 ||
        frames > PRIME_LINK_REMOTE_MAX_BLOCK) return 0;
    uint64_t guard = atomic_load_explicit(&ring->write_guard, memory_order_relaxed);
    if ((guard & 1u) != 0 || !atomic_compare_exchange_strong_explicit(
            &ring->write_guard, &guard, guard + 1,
            memory_order_acq_rel, memory_order_relaxed)) return 0;
    uint64_t start = atomic_load_explicit(&ring->write_seq, memory_order_relaxed);
    uint32_t offset = (uint32_t)(start & (PRIME_LINK_REMOTE_CAPACITY - 1u));
    uint32_t first = PRIME_LINK_REMOTE_CAPACITY - offset;
    if (first > frames) first = frames;
    memcpy(&ring->pcm[offset * 2u], stereo, (size_t)first * 2u * sizeof(int32_t));
    if (first < frames)
        memcpy(ring->pcm, stereo + first * 2u,
               (size_t)(frames - first) * 2u * sizeof(int32_t));
    atomic_store_explicit(&ring->write_seq, start + frames, memory_order_release);
    atomic_store_explicit(&ring->write_guard, guard + 2, memory_order_release);
    return 1;
}

int prime_link_remote_ring_read(const struct prime_link_remote_ring *ring,
                                struct prime_link_remote_reader *reader,
                                int32_t *stereo, uint32_t frames) {
    if (stereo == 0 || frames == 0 || frames > PRIME_LINK_REMOTE_MAX_BLOCK) return 0;
    memset(stereo, 0, (size_t)frames * 2u * sizeof(int32_t));
    if (!valid(ring) || reader == 0 ||
        atomic_load_explicit(&ring->active, memory_order_acquire) != 1) {
        if (reader != 0) {
            reader->primed = 0;
            if (valid(ring))
                reader->cursor = atomic_load_explicit(&ring->write_seq,
                                                       memory_order_acquire);
        }
        return 0;
    }
    uint64_t before = atomic_load_explicit(&ring->write_guard, memory_order_acquire);
    if (before & 1u) return 0;
    uint64_t written = atomic_load_explicit(&ring->write_seq, memory_order_acquire);
    if (reader->cursor > written ||
        written - reader->cursor > PRIME_LINK_REMOTE_CAPACITY) {
        reader->cursor = written;
        reader->primed = 0;
        return 0;
    }
    if (!reader->primed) {
        if (written - reader->cursor < PRIME_LINK_REMOTE_PREBUFFER) return 0;
        reader->cursor = written - PRIME_LINK_REMOTE_PREBUFFER;
        reader->primed = 1;
    }
    if (written - reader->cursor < frames) {
        reader->cursor = written;
        reader->primed = 0;
        return 0;
    }
    uint32_t offset = (uint32_t)(reader->cursor & (PRIME_LINK_REMOTE_CAPACITY - 1u));
    uint32_t first = PRIME_LINK_REMOTE_CAPACITY - offset;
    if (first > frames) first = frames;
    memcpy(stereo, &ring->pcm[offset * 2u], (size_t)first * 2u * sizeof(int32_t));
    if (first < frames)
        memcpy(stereo + first * 2u, ring->pcm,
               (size_t)(frames - first) * 2u * sizeof(int32_t));
    atomic_thread_fence(memory_order_acquire);
    if (atomic_load_explicit(&ring->write_guard, memory_order_acquire) != before) {
        memset(stereo, 0, (size_t)frames * 2u * sizeof(int32_t));
        return 0;
    }
    reader->cursor += frames;
    return 1;
}

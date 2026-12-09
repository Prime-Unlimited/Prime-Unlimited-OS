#define _GNU_SOURCE
#include "deck_render_observer.h"

#include <dlfcn.h>
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>

typedef uintptr_t (*render_fn)(void *, uintptr_t, void *, uint32_t, void *,
                               uint32_t, void *, void *);

static uintptr_t fake_render(void *self, uintptr_t a1, void *a2, uint32_t channels,
                             void *buffers, uint32_t frames, void *a6, void *a7) {
    (void)a2; (void)a6; (void)a7;
    float **output = buffers;
    for (uint32_t c = 0; c < channels; ++c)
        for (uint32_t i = 0; i < frames; ++i) output[c][i] = (float)(c + i);
    return (uintptr_t)self + a1 + frames;
}

int main(int argc, char **argv) {
    if (argc != 2) return 2;
    long page_size = sysconf(_SC_PAGESIZE);
    void **table = mmap(NULL, (size_t)page_size, PROT_READ | PROT_WRITE,
                        MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (table == MAP_FAILED) return 3;
    table[4] = (void *)fake_render;
    if (mprotect(table, (size_t)page_size, PROT_READ) != 0) return 4;
    void *library = dlopen(argv[1], RTLD_NOW | RTLD_LOCAL);
    if (library == NULL) { fprintf(stderr, "%s\n", dlerror()); return 5; }
    int (*install)(void **, void *, struct observer_record *) =
        dlsym(library, "prime_link_observer_test_install");
    struct observer_record record = {0};
    setenv("PRIME_LINK_OBSERVER_TEST", "1", 1);
    setenv("PRIME_LINK_OBSERVER_TEST_MIXER", "1", 1);
    setenv("PRIME_LINK_OBSERVER_TEST_PCM", "1", 1);
    if (install == NULL || install(&table[4], (void *)main, &record) == 0)
        return 6; /* wrong target must not be patched */
    int install_result = install(&table[4], (void *)fake_render, &record);
    if (install_result != 0) {
        fprintf(stderr, "test install failed: result=%d errno=%d entry=%p expected=%p\n",
                install_result, errno, table[4], (void *)fake_render);
        return 7;
    }
    float left[PRIME_LINK_PCM_FRAMES], right[PRIME_LINK_PCM_FRAMES];
    float *output[2] = {left, right};
    uintptr_t source1 = 0x1111, source2 = 0x2222;
    uintptr_t source_records[4] = {(uintptr_t)&source1, 0, (uintptr_t)&source2, 0};
    uintptr_t fake_object[28] = {0};
    fake_object[0xa0 / 8] = (uintptr_t)source_records;
    fake_object[0xa8 / 8] = (uintptr_t)(source_records + 4);
    render_fn selected = (render_fn)table[4];
    uintptr_t result = selected(fake_object, 7, NULL, 2, output,
                                PRIME_LINK_PCM_FRAMES, NULL, NULL);
    int (*copy_pcm)(const struct observer_record *, unsigned, uint64_t,
                    struct observer_pcm_copy *) =
        dlsym(library, "prime_link_observer_pcm_copy");
    struct observer_pcm_copy copied = {0};
    uint64_t expected_hash = UINT64_C(14695981039346656037);
    expected_hash = (expected_hash ^ source1) * UINT64_C(1099511628211);
    expected_hash = (expected_hash ^ source2) * UINT64_C(1099511628211);
    if (result != (uintptr_t)fake_object + 7 + PRIME_LINK_PCM_FRAMES ||
        left[255] != 255 || right[255] != 256 ||
        atomic_load(&record.calls) != 1 ||
        atomic_load(&record.instances[0]) != (uintptr_t)fake_object ||
        atomic_load(&record.instance_calls[0]) != 1 ||
        atomic_load(&record.source_count[0]) != 2 ||
        atomic_load(&record.source_vtable[0]) != source1 ||
        atomic_load(&record.source_type_hash[0]) != expected_hash ||
        atomic_load(&record.peak_ppm[0]) != 1000000 ||
        atomic_load(&record.last_channels) != 2 ||
        atomic_load(&record.last_frames) != PRIME_LINK_PCM_FRAMES ||
        copy_pcm == NULL || !copy_pcm(&record, 0, 1, &copied) ||
        copied.frames != PRIME_LINK_PCM_FRAMES ||
        copied.left[255] != 255 || copied.right[255] != 256 ||
        copy_pcm(&record, 0, 2, &copied))
        return 8;
    dlclose(library);
    if (table[4] != (void *)fake_render) return 9;
    munmap(table, (size_t)page_size);
    puts("deck-render-observer-test: ok");
    return 0;
}

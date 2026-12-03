#ifndef PRIME_LINK_OBSERVER_STEM_H
#define PRIME_LINK_OBSERVER_STEM_H

#include "deck_render_observer.h"
#include "local_stem.h"

/* Reads one aligned four-channel block from an observer mapping. The caller
 * must supply a pilot-calibrated gate for that exact Engine generation. */
int prime_link_observer_local_stem(const struct observer_record *record,
                                   const struct prime_link_stem_gate *gate,
                                   int32_t output[PRIME_LINK_PCM_FRAMES * 2],
                                   uint64_t *sequence);

#endif

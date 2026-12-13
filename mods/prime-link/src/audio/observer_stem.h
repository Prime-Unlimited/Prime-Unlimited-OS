#ifndef PRIME_LINK_OBSERVER_STEM_H
#define PRIME_LINK_OBSERVER_STEM_H

#include "deck_render_observer.h"
#include "local_stem.h"

/* Converts one unambiguous off/on Deck 4 pilot comparison into an identity
 * bound to the current observer generation. Clears gate on failure. */
int prime_link_observer_gate_from_pilot(const struct observer_record *record,
                                        const uint32_t off[4],
                                        const uint32_t on[4],
                                        struct prime_link_stem_gate *gate);

/* Reads one aligned four-channel block from an observer mapping. The caller
 * must supply a pilot-calibrated gate for that exact Engine generation. */
int prime_link_observer_local_stem(const struct observer_record *record,
                                   const struct prime_link_stem_gate *gate,
                                   int32_t output[PRIME_LINK_PCM_FRAMES * 2],
                                   uint64_t *sequence);

/* Reads a specific complete callback from the observer's bounded history.
 * Returns zero if it was overwritten or has not completed on every channel. */
int prime_link_observer_local_stem_at(const struct observer_record *record,
                                      const struct prime_link_stem_gate *gate,
                                      uint64_t target,
                                      int32_t output[PRIME_LINK_PCM_FRAMES * 2],
                                      uint64_t *sequence);

#endif

#ifndef PRIME_LINK_CHANNEL_CALIBRATION_H
#define PRIME_LINK_CHANNEL_CALIBRATION_H

#include <stdint.h>

/* Returns the unique Deck 4 Line In channel, or -1 when calibration is unsafe.
 * Peaks are parts per million of full scale from matched off/on windows. */
int prime_link_find_pilot_channel(const uint32_t *off, const uint32_t *on,
                                  unsigned count);

#endif

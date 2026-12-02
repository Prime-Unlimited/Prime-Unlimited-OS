#ifndef PRIME_LINK_OUTPUT_MIX_H
#define PRIME_LINK_OUTPUT_MIX_H

#include <stddef.h>
#include <stdint.h>

// Copies an eight-channel S32_LE output block and adds stereo remote samples
// to an explicitly selected pair. No allocation, I/O, lock, or source write.
// gain_q15 ranges from 0 to 32768. On invalid input, returns 0 and leaves
// the destination untouched.
int prime_link_mix_remote_output(int32_t *destination, size_t destination_samples,
                                 const int32_t *local, size_t local_samples,
                                 const int32_t *remote_stereo, size_t remote_samples,
                                 size_t frames, unsigned left, unsigned right,
                                 uint16_t gain_q15);

#endif

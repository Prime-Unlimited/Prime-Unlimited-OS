#ifndef PRIME_LINK_LOCAL_STEM_PRODUCER_H
#define PRIME_LINK_LOCAL_STEM_PRODUCER_H

#include "local_stem_ring.h"

int prime_link_stem_producer_step(struct prime_link_stem_ring *ring,
                                  const struct observer_record *observer,
                                  const struct prime_link_stem_gate *gate);

#endif

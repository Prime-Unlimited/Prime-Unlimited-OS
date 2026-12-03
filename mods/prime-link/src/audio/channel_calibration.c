#include "channel_calibration.h"

int prime_link_find_pilot_channel(const uint32_t *off, const uint32_t *on,
                                  unsigned count) {
    if (off == 0 || on == 0 || count != 4) return -1;
    int selected = -1;
    for (unsigned i = 0; i < count; ++i) {
        if (off[i] > 2000) return -1; /* local decks must be silent */
        uint32_t rise = on[i] > off[i] ? on[i] - off[i] : 0;
        if (rise >= 10000 && on[i] >= 15000) {
            if (selected >= 0) return -1;
            selected = (int)i;
        } else if (rise > 1000) {
            return -1; /* pilot leaked into another channel */
        }
    }
    return selected;
}

#include "deck_render_observer.h"

#include <stdio.h>

int main(int argc, char **argv) {
    if (argc != 2) return 2;
    if (prime_link_observer_test_engine_file(argv[1], 1) != 2 ||
        prime_link_observer_test_engine_file(argv[1], 0) != 0 ||
        prime_link_observer_test_engine_file("/bin/sh", 1) != 0) return 3;
    puts("deck-render-observer-build-test: ok");
    return 0;
}

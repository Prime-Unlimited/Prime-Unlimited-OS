#include <dlfcn.h>
#include <stdio.h>
#include <stdlib.h>

typedef struct _snd_ctl snd_ctl_t;
typedef struct _snd_ctl_elem_list snd_ctl_elem_list_t;

int main(int argc, char **argv) {
    void *library = dlopen("libasound.so.2", RTLD_NOW | RTLD_LOCAL);
    if (library == NULL) return 2;
    int (*ctl_open)(snd_ctl_t **, const char *, int) = dlsym(library, "snd_ctl_open");
    int (*ctl_close)(snd_ctl_t *) = dlsym(library, "snd_ctl_close");
    int (*list_malloc)(snd_ctl_elem_list_t **) = dlsym(library, "snd_ctl_elem_list_malloc");
    void (*list_free)(snd_ctl_elem_list_t *) = dlsym(library, "snd_ctl_elem_list_free");
    int (*list_read)(snd_ctl_t *, snd_ctl_elem_list_t *) = dlsym(library, "snd_ctl_elem_list");
    int (*list_space)(snd_ctl_elem_list_t *, unsigned) = dlsym(library, "snd_ctl_elem_list_alloc_space");
    unsigned (*list_count)(const snd_ctl_elem_list_t *) = dlsym(library, "snd_ctl_elem_list_get_count");
    const char *(*list_name)(const snd_ctl_elem_list_t *, unsigned) = dlsym(library, "snd_ctl_elem_list_get_name");
    if (!ctl_open || !ctl_close || !list_malloc || !list_free || !list_read ||
        !list_space || !list_count || !list_name) return 3;
    snd_ctl_t *ctl = NULL;
    snd_ctl_elem_list_t *list = NULL;
    int result = 0;
    if (argc != 2 || (argv[1][0] != '0' && argv[1][0] != '1') || argv[1][1] != '\0') return 4;
    const char *card = argv[1][0] == '0' ? "hw:0" : "hw:1";
    if (ctl_open(&ctl, card, 0) < 0 || ctl == NULL) return 4;
    if (list_malloc(&list) < 0 || list == NULL) { result = 5; goto done; }
    if (list_read(ctl, list) < 0) { result = 6; goto done; }
    unsigned count = list_count(list);
    printf("%s controls=%u\n", card, count);
    if (count > 4096 || list_space(list, count) < 0 || list_read(ctl, list) < 0) {
        result = 7; goto done;
    }
    for (unsigned index = 0; index < count; ++index) {
        const char *name = list_name(list, index);
        if (name != NULL) printf("%u\t%s\n", index, name);
    }
done:
    if (list != NULL) list_free(list);
    ctl_close(ctl);
    dlclose(library);
    return result;
}

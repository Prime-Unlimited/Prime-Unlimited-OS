#define _POSIX_C_SOURCE 200809L
#include <arpa/inet.h>
#include <errno.h>
#include <fcntl.h>
#include <ifaddrs.h>
#include <netinet/in.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/select.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <time.h>
#include <unistd.h>

#include "web_assets.h"

#define HTTP_PORT 9139
#define DISCOVERY_PORT 9138
#define REQUEST_MAX 65536
#define BODY_MAX 32768

static volatile sig_atomic_t running = 1;
static char pairing_code[7] = "000000";
static time_t pairing_until;
static char auth_token[65];
static char pending_command[BODY_MAX] = "{}";
static char bridge_state[BODY_MAX] = "{\"bridgeOnline\":false}";
static time_t bridge_seen;
static time_t paired_at;
static char paired_address[INET_ADDRSTRLEN];

static void lan_address(char *out, size_t capacity) {
    int probe = socket(AF_INET, SOCK_DGRAM, 0);
    if (probe >= 0) {
        struct sockaddr_in destination, local;
        socklen_t local_length = sizeof(local);
        memset(&destination, 0, sizeof(destination));
        destination.sin_family = AF_INET;
        destination.sin_port = htons(53);
        inet_pton(AF_INET, "1.1.1.1", &destination.sin_addr);
        if (connect(probe, (struct sockaddr *)&destination, sizeof(destination)) == 0 &&
            getsockname(probe, (struct sockaddr *)&local, &local_length) == 0 &&
            local.sin_addr.s_addr != htonl(INADDR_ANY) &&
            (ntohl(local.sin_addr.s_addr) >> 24) != 127 &&
            inet_ntop(AF_INET, &local.sin_addr, out, capacity)) {
            close(probe);
            return;
        }
        close(probe);
    }
    struct ifaddrs *interfaces = NULL;
    out[0] = 0;
    if (getifaddrs(&interfaces) != 0) return;
    for (struct ifaddrs *item = interfaces; item; item = item->ifa_next) {
        if (!item->ifa_addr || item->ifa_addr->sa_family != AF_INET) continue;
        struct sockaddr_in *address = (struct sockaddr_in *)item->ifa_addr;
        if ((ntohl(address->sin_addr.s_addr) >> 24) == 127) continue;
        if (inet_ntop(AF_INET, &address->sin_addr, out, capacity)) break;
    }
    freeifaddrs(interfaces);
}

static void stop_server(int sig) { (void)sig; running = 0; }

static int random_bytes(unsigned char *out, size_t count) {
    int fd = open("/dev/urandom", O_RDONLY);
    if (fd < 0) return -1;
    size_t done = 0;
    while (done < count) {
        ssize_t got = read(fd, out + done, count - done);
        if (got <= 0) { close(fd); return -1; }
        done += (size_t)got;
    }
    close(fd);
    return 0;
}

static void make_token(void) {
    static const char hex[] = "0123456789abcdef";
    unsigned char raw[32];
    if (random_bytes(raw, sizeof(raw)) != 0) exit(2);
    for (size_t i = 0; i < sizeof(raw); ++i) {
        auth_token[i * 2] = hex[raw[i] >> 4];
        auth_token[i * 2 + 1] = hex[raw[i] & 15];
    }
    auth_token[64] = 0;
}

static void new_pairing_code(void) {
    unsigned char raw[4];
    if (random_bytes(raw, sizeof(raw)) != 0) exit(2);
    unsigned value = ((unsigned)raw[0] << 24) | ((unsigned)raw[1] << 16) | ((unsigned)raw[2] << 8) | raw[3];
    snprintf(pairing_code, sizeof(pairing_code), "%06u", value % 1000000U);
    pairing_until = time(NULL) + 300;
    paired_at = 0;
    paired_address[0] = 0;
}

static int listen_socket(int type, int port) {
    int fd = socket(AF_INET, type, 0), yes = 1;
    if (fd < 0) return -1;
    setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &yes, sizeof(yes));
    struct sockaddr_in addr;
    memset(&addr, 0, sizeof(addr));
    addr.sin_family = AF_INET;
    addr.sin_port = htons((unsigned short)port);
    addr.sin_addr.s_addr = htonl(INADDR_ANY);
    if (bind(fd, (struct sockaddr *)&addr, sizeof(addr)) != 0 || (type == SOCK_STREAM && listen(fd, 16) != 0)) {
        close(fd); return -1;
    }
    return fd;
}

static void reply_bytes(int fd, int status, const char *type, const void *body, size_t length) {
    const char *text = status == 200 ? "OK" : status == 201 ? "Created" : status == 400 ? "Bad Request" : status == 401 ? "Unauthorized" : status == 404 ? "Not Found" : "Service Unavailable";
    char header[512];
    int n = snprintf(header, sizeof(header), "HTTP/1.1 %d %s\r\nContent-Type: %s\r\nContent-Length: %zu\r\nCache-Control: no-store\r\nAccess-Control-Allow-Origin: *\r\nConnection: close\r\n\r\n", status, text, type, length);
    if (n > 0) { ssize_t sent = write(fd, header, (size_t)n); (void)sent; }
    if (length) { ssize_t sent = write(fd, body, length); (void)sent; }
}

static void reply_text(int fd, int status, const char *type, const char *body) {
    reply_bytes(fd, status, type, body, strlen(body));
}

static int is_loopback(const struct sockaddr_in *peer) {
    return (ntohl(peer->sin_addr.s_addr) >> 24) == 127;
}

static int authorized(const char *target) {
    const char *mark = strstr(target, "token=");
    if (!mark) return 0;
    mark += 6;
    return strlen(auth_token) == 64 && strncmp(mark, auth_token, 64) == 0 && (mark[64] == 0 || mark[64] == '&');
}

static const char *json_string(const char *body, const char *key, char *out, size_t capacity) {
    char needle[64];
    snprintf(needle, sizeof(needle), "\"%s\"", key);
    const char *p = strstr(body, needle);
    if (!p || !(p = strchr(p + strlen(needle), ':'))) return NULL;
    while (*++p == ' ' || *p == '\t') {}
    if (*p != '"') return NULL;
    ++p;
    size_t used = 0;
    while (*p && *p != '"' && used + 1 < capacity) out[used++] = *p++;
    if (*p != '"') return NULL;
    out[used] = 0;
    return out;
}

static void handle_http(int fd, const struct sockaddr_in *peer) {
    char request[REQUEST_MAX + 1];
    size_t used = 0;
    struct timeval timeout = {2, 0};
    setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &timeout, sizeof(timeout));
    while (used < REQUEST_MAX) {
        ssize_t got = read(fd, request + used, REQUEST_MAX - used);
        if (got <= 0) break;
        used += (size_t)got;
        request[used] = 0;
        char *header_end = strstr(request, "\r\n\r\n");
        if (header_end) {
            size_t content_length = 0;
            char *length = strstr(request, "Content-Length:");
            if (length && length < header_end) content_length = (size_t)strtoul(length + 15, NULL, 10);
            if (used >= (size_t)(header_end + 4 - request) + content_length) break;
        }
    }
    request[used] = 0;
    char method[8], target[1024];
    if (sscanf(request, "%7s %1023s", method, target) != 2) { reply_text(fd, 400, "text/plain", "bad request"); return; }
    char *body = strstr(request, "\r\n\r\n");
    body = body ? body + 4 : request + used;

    if (!strcmp(method, "GET") && (!strcmp(target, "/") || !strncmp(target, "/?", 2))) {
        reply_bytes(fd, 200, "text/html; charset=utf-8", web_app, web_app_len); return;
    }
    if (!strcmp(method, "GET") && !strcmp(target, "/v1/info")) {
        char address[INET_ADDRSTRLEN], response[256]; lan_address(address, sizeof(address));
        if (address[0])
            snprintf(response, sizeof(response), "{\"protocol\":1,\"name\":\"Prime Remote Touch FX\",\"model\":\"Prime\",\"port\":9139,\"httpUrl\":\"http://%s:9139/\"}", address);
        else
            snprintf(response, sizeof(response), "{\"protocol\":1,\"name\":\"Prime Remote Touch FX\",\"model\":\"Prime\",\"port\":9139,\"httpUrl\":\"\"}");
        reply_text(fd, 200, "application/json", response); return;
    }
    if (!strcmp(method, "POST") && !strcmp(target, "/v1/pair/start") && is_loopback(peer)) {
        new_pairing_code();
        char response[96]; snprintf(response, sizeof(response), "{\"code\":\"%s\",\"expiresIn\":300}", pairing_code);
        reply_text(fd, 200, "application/json", response); return;
    }
    if (!strcmp(method, "POST") && !strcmp(target, "/v1/pair")) {
        char code[16];
        if (time(NULL) <= pairing_until && json_string(body, "code", code, sizeof(code)) && strcmp(code, pairing_code) == 0) {
            char response[128]; snprintf(response, sizeof(response), "{\"token\":\"%s\"}", auth_token);
            pairing_until = 0;
            paired_at = time(NULL);
            if (!inet_ntop(AF_INET, &peer->sin_addr, paired_address, sizeof(paired_address)))
                snprintf(paired_address, sizeof(paired_address), "unknown");
            reply_text(fd, 201, "application/json", response);
        } else reply_text(fd, 401, "application/json", "{\"error\":\"pairing failed\"}");
        return;
    }
    if (!strcmp(method, "GET") && !strcmp(target, "/v1/pair/status") && is_loopback(peer)) {
        char response[160];
        if (paired_at > 0)
            snprintf(response, sizeof(response), "{\"paired\":true,\"address\":\"%s\",\"pairedAt\":%ld}", paired_address, (long)paired_at);
        else
            snprintf(response, sizeof(response), "{\"paired\":false}");
        reply_text(fd, 200, "application/json", response); return;
    }
    if (!strcmp(method, "GET") && !strncmp(target, "/v1/state?", 10)) {
        if (!authorized(target)) { reply_text(fd, 401, "text/plain", "unauthorized"); return; }
        char response[BODY_MAX + 80];
        const char *trim = bridge_state;
        while (*trim == ' ' || *trim == '\n') ++trim;
        if (*trim == '{') snprintf(response, sizeof(response), "{\"bridgeOnline\":%s,%s", time(NULL) - bridge_seen < 3 ? "true" : "false", trim + 1);
        else snprintf(response, sizeof(response), "{\"bridgeOnline\":false}");
        reply_text(fd, 200, "application/json", response); return;
    }
    if (!strcmp(method, "POST") && !strncmp(target, "/v1/control?", 12)) {
        if (!authorized(target) || strlen(body) >= sizeof(pending_command)) { reply_text(fd, 401, "text/plain", "unauthorized"); return; }
        strcpy(pending_command, body); reply_text(fd, 200, "application/json", "{\"accepted\":true}"); return;
    }
    if (!strcmp(method, "GET") && !strcmp(target, "/v1/bridge/poll") && is_loopback(peer)) {
        reply_text(fd, 200, "application/json", pending_command); strcpy(pending_command, "{}"); return;
    }
    if (!strcmp(method, "POST") && !strcmp(target, "/v1/bridge/state") && is_loopback(peer)) {
        if (strlen(body) >= sizeof(bridge_state)) { reply_text(fd, 400, "text/plain", "too large"); return; }
        strcpy(bridge_state, body); bridge_seen = time(NULL); reply_text(fd, 200, "application/json", "{\"ok\":true}"); return;
    }
    reply_text(fd, 404, "text/plain", "not found");
}

static void handle_discovery(int fd) {
    char data[256]; struct sockaddr_in peer; socklen_t size = sizeof(peer);
    ssize_t got = recvfrom(fd, data, sizeof(data) - 1, 0, (struct sockaddr *)&peer, &size);
    if (got <= 0) return;
    data[got] = 0;
    if (!strcmp(data, "PU_TOUCH_FX_DISCOVER_V1")) {
        const char response[] = "{\"protocol\":1,\"service\":\"remote-touch-fx\",\"name\":\"Prime Remote Touch FX\",\"port\":9139}";
        sendto(fd, response, sizeof(response) - 1, 0, (struct sockaddr *)&peer, size);
    }
}

int main(int argc, char **argv) {
    (void)argc; (void)argv;
    signal(SIGINT, stop_server); signal(SIGTERM, stop_server); signal(SIGPIPE, SIG_IGN);
    make_token();
    int tcp = listen_socket(SOCK_STREAM, HTTP_PORT), udp = listen_socket(SOCK_DGRAM, DISCOVERY_PORT);
    if (tcp < 0 || udp < 0) return 1;
    while (running) {
        fd_set readfds; FD_ZERO(&readfds); FD_SET(tcp, &readfds); FD_SET(udp, &readfds);
        int maxfd = tcp > udp ? tcp : udp; struct timeval wait = {1, 0};
        int ready = select(maxfd + 1, &readfds, NULL, NULL, &wait);
        if (ready < 0 && errno != EINTR) break;
        if (ready > 0 && FD_ISSET(udp, &readfds)) handle_discovery(udp);
        if (ready > 0 && FD_ISSET(tcp, &readfds)) {
            struct sockaddr_in peer; socklen_t size = sizeof(peer); int client = accept(tcp, (struct sockaddr *)&peer, &size);
            if (client >= 0) { handle_http(client, &peer); close(client); }
        }
    }
    close(tcp); close(udp); return 0;
}

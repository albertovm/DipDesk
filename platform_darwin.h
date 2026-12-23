#ifndef DIPDESK_DARWIN_H
#define DIPDESK_DARWIN_H
char *dipdesk_ports(void);
void dipdesk_window(const char *url);
void dipdesk_error(const char *message);
int dipdesk_activate(int pid);
#endif

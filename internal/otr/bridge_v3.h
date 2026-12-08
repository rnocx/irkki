#ifndef IRKKI_OTR_V3_H
#define IRKKI_OTR_V3_H
#include "bridge.h"
typedef struct irkki_otr_v3 irkki_otr_v3;
irkki_otr_v3 *irkki_otr_v3_new(const char *,const char *);
void irkki_otr_v3_free(irkki_otr_v3 *);
int irkki_otr_v3_run(irkki_otr_v3 *,const char *,const char *,const char *,int);
irkki_otr_packet *irkki_otr_v3_packets(irkki_otr_v3 *);
void irkki_otr_v3_clear(irkki_otr_v3 *);
#endif

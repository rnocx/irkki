//go:build libotr && cgo

// This adapter is GPL-3.0 licensed, like Irkki. libotr is dynamically linked.
#include "bridge.h"
#include <stdlib.h>
#include <string.h>
#include <stdio.h>
#include <unistd.h>
#include <fcntl.h>
#include <sys/stat.h>
#include <libotr/proto.h>
#include <libotr/message.h>
#include <libotr/privkey.h>
struct start {
    char *peer;
    struct start *next;
};
struct irkki_otr {
    char *nick;
    struct start *starts;
    OtrlUserState us;
    char *dir;
    int budget, failed, count;
    irkki_otr_packet *head, **tail;
};
static const char *account = "irkki", *protocol = "irc";
static void add(irkki_otr *o,int kind,const char *peer,const char *text) {
    if (++o->count>512) {
        o->failed=1;
        return;
    }
    irkki_otr_packet *p=calloc(1,sizeof(*p));
    if (!p) {
        o->failed=1;
        return;
    }
    p->kind=kind;
    p->peer=strdup(peer?peer:"");
    p->text=strdup(text?text:"");
    if (!p->peer || !p->text) {
        free(p->peer);
        free(p->text);
        free(p);
        o->failed=1;
        return;
    }
    *o->tail=p;
    o->tail=&p->next;
}
static void fail(irkki_otr *o,const char *text) {
    o->failed=1;
    add(o,3,"",text);
}
void irkki_otr_clear(irkki_otr *o) {
    irkki_otr_packet *p=o->head;
    while (p) {
        irkki_otr_packet *n=p->next;
        free(p->peer);
        free(p->text);
        free(p);
        p=n;
    }
    o->head=NULL;
    o->tail=&o->head;
    o->count=0;
    o->failed=0;
}
irkki_otr_packet *irkki_otr_packets(irkki_otr *o) {
    return o->head;
}
static char *path(irkki_otr *o,const char *name) {
    size_t n=strlen(o->dir)+strlen(name)+2;
    char *p=malloc(n);
    if(p)snprintf(p,n,"%s/%s",o->dir,name);
    return p;
}
// All writes use private exclusive temporary files and an atomic rename.
static int save(irkki_otr *o,const char *name,int kind) {
    char tmpname[64];
    snprintf(tmpname,sizeof(tmpname),"%s.tmp",name);
    char *tmp=path(o,tmpname),*dest=path(o,name);
    if(!tmp || !dest) {
        free(tmp);
        free(dest);
        return -1;
    }
    int fd=open(tmp,O_CREAT|O_EXCL|O_RDWR,0600);
    if(fd<0) {
        free(tmp);
        free(dest);
        return -1;
    }
    FILE *f=fdopen(fd,"w+");
    if(!f) {
        close(fd);
        unlink(tmp);
        free(tmp);
        free(dest);
        return -1;
    }
    gcry_error_t err;
    if(kind==0)err=otrl_privkey_generate_FILEp(o->us,f,account,protocol);
    else if(kind==1)err=otrl_privkey_write_fingerprints_FILEp(o->us,f);
    else err=otrl_instag_generate_FILEp(o->us,f,account,protocol);
    int bad=err!=0;
    if(fflush(f)!=0 || fsync(fd)!=0)bad=1;
    if(fclose(f)!=0)bad=1;
    if(!bad && rename(tmp,dest)!=0)bad=1;
    if(bad)unlink(tmp);
    free(tmp);
    free(dest);
    return bad?-1:0;
}
static OtrlPolicy policy(void *data,ConnContext *ctx) {
    (void)data;
    (void)ctx;
    return OTRL_POLICY_ALLOW_V3|OTRL_POLICY_REQUIRE_ENCRYPTION;
}
static int online(void *data,const char *a,const char *p,const char *r) {
    (void)data;
    (void)a;
    (void)p;
    (void)r;
    return 1;
}
static int maxsize(void *data,ConnContext *ctx) {
    (void)ctx;
    return ((irkki_otr*)data)->budget;
}
static void inject(void *data,const char *a,const char *p,const char *r,const char *m) {
    irkki_otr *o=data;
    if(strlen(m)<=(size_t)o->budget) {
        add(o,1,r,m);
        return;
    }
    // libotr disconnects bypass its usual fragmentation path. Fragment those
    // frames through libotr as well, using their actual recipient instance.
    otrl_instag_t sender=0,receiver=0;
    if(otrl_proto_instance(m,&sender,&receiver)) {
        fail(o,"Invalid OTR message");
        return;
    }
    ConnContext *ctx=otrl_context_find(o->us,r,a,p,receiver,0,NULL,NULL,NULL);
    if(!ctx || ctx->protocol_version!=3) {
        fail(o,"Cannot fragment OTR message");
        return;
    }
    int count=((int)strlen(m)-1)/(o->budget-37)+1;
    char **fragments=NULL;
    if(otrl_proto_fragment_create(o->budget,count,&fragments,ctx,m)) {
        fail(o,"OTR fragmentation failed");
        return;
    }
    for(int i=0;i<count;i++)add(o,1,r,fragments[i]);
    otrl_proto_fragment_free(&fragments,count);
}
static void fingerprints(void *data) {
    if(save(data,"fingerprints",1))fail(data,"Cannot save OTR fingerprints; sending is blocked");
}
static void instag(void *data,const char *a,const char *p) {
    (void)a;
    (void)p;
    if(save(data,"instags",2))fail(data,"Cannot save OTR instance tag");
}
static void status(irkki_otr *o,ConnContext *ctx) {
    char own[45],remote[45],line[320];
    if(otrl_privkey_fingerprint(o->us,own,account,protocol)) {
        snprintf(line,sizeof(line),"Your OTR fingerprint: %s",own);
        add(o,3,"",line);
    }
    if(ctx && ctx->msgstate==OTRL_MSGSTATE_ENCRYPTED && ctx->protocol_version==3 && ctx->active_fingerprint) {
        otrl_privkey_hash_to_human(remote,ctx->active_fingerprint->fingerprint);
        snprintf(line,sizeof(line),"OTRv3 with %s: %s; peer fingerprint: %s",ctx->username,otrl_context_is_fingerprint_trusted(ctx->active_fingerprint)?"verified":"UNVERIFIED (sending blocked; verify out of band)",remote);
    }
    else snprintf(line,sizeof(line),"OTR session is not encrypted; plaintext sends are blocked");
    add(o,3,"",line);
}
static void secure(void *data,ConnContext *ctx) {
    status(data,ctx);
}
static void insecure(void *data,ConnContext *ctx) {
    (void)ctx;
    add(data,3,"","OTR session ended; plaintext sends remain blocked");
}
static void stillsecure(void *data,ConnContext *ctx,int reply) {
    (void)reply;
    status(data,ctx);
}
static void event(void *data,OtrlMessageEvent ev,ConnContext *ctx,const char *m,gcry_error_t err) {
    (void)ctx;
    (void)m;
    (void)err;
    switch(ev) {
        case OTRL_MSGEVENT_ENCRYPTION_ERROR:case OTRL_MSGEVENT_SETUP_ERROR: case OTRL_MSGEVENT_RCVDMSG_UNREADABLE:case OTRL_MSGEVENT_RCVDMSG_MALFORMED: add(data,3,"","OTR protocol error; message was not delivered");
        break;
        case OTRL_MSGEVENT_CONNECTION_ENDED:insecure(data,ctx);
        break;
        default:break;
    }
}
static void smp(void *data,OtrlSMPEvent ev,ConnContext *ctx,unsigned short progress,char *question) {
    (void)ctx;
    (void)progress;
    (void)question;
    if(ev==OTRL_SMPEVENT_ASK_FOR_SECRET || ev==OTRL_SMPEVENT_ASK_FOR_ANSWER) add(data,3,"","SMP authentication is not supported here; compare full fingerprints out of band and use /otr verify");
}
static const OtrlMessageAppOps ops= {
    .policy=policy,.is_logged_in=online,.inject_message=inject, .write_fingerprints=fingerprints,.gone_secure=secure,.gone_insecure=insecure, .still_secure=stillsecure,.max_message_size=maxsize,.handle_msg_event=event, .create_instag=instag,.handle_smp_event=smp
};
irkki_otr *irkki_otr_new(const char *dir,const char *nick) {
    static int initialized=0;
    if(!initialized) {
        if(otrl_init(OTRL_VERSION_MAJOR,OTRL_VERSION_MINOR,OTRL_VERSION_SUB)!=0)return NULL;
        initialized=1;
    }
    irkki_otr *o=calloc(1,sizeof(*o));
    if(!o)return NULL;
    o->nick=strdup(nick);
    o->dir=strdup(dir);
    o->us=otrl_userstate_create();
    o->tail=&o->head;
    o->budget=80;
    if(!o->nick || !o->dir || !o->us) {
        irkki_otr_free(o);
        return NULL;
    }
    char *key=path(o,"keys"),*fp=path(o,"fingerprints"),*it=path(o,"instags");
    if(!key || !fp || !it) {
        free(key);
        free(fp);
        free(it);
        irkki_otr_free(o);
        return NULL;
    }
    int bad=0;
    if(access(key,F_OK)==0)bad=otrl_privkey_read(o->us,key)!=0;
    else bad=save(o,"keys",0)!=0;
    if(!bad && !otrl_privkey_find(o->us,account,protocol))bad=1;
    if(!bad && access(fp,F_OK)==0)bad=otrl_privkey_read_fingerprints(o->us,fp,NULL,NULL)!=0;
    if(!bad && access(it,F_OK)==0)bad=otrl_instag_read(o->us,it)!=0;
    free(key);
    free(fp);
    free(it);
    if(bad) {
        irkki_otr_free(o);
        return NULL;
    }
    return o;
}
void irkki_otr_free(irkki_otr *o) {
    if(!o)return;
    irkki_otr_clear(o);
    if(o->us)otrl_userstate_free(o->us);
    free(o->dir);
    free(o->nick);
    while(o->starts) {
        struct start *n=o->starts->next;
        free(o->starts->peer);
        free(o->starts);
        o->starts=n;
    }
    free(o);
}
static ConnContext *recent(irkki_otr *o,const char *peer) {
    return otrl_context_find(o->us,peer,account,protocol,OTRL_INSTAG_RECENT_RECEIVED,0,NULL,NULL,NULL);
}
int irkki_otr_run(irkki_otr *o,const char *op,const char *peer,const char *text,int budget) {
    irkki_otr_clear(o);
    o->budget=budget;
    if(budget<64 || budget>450) {
        fail(o,"IRC message budget is too small for OTR");
        return 1;
    }
    ConnContext *ctx=recent(o,peer);
    if(!strcmp(op,"nick")) {
        char *n=strdup(text);
        if(!n)fail(o,"Cannot set OTR nickname");
        else {
            free(o->nick);
            o->nick=n;
        }
    }
    else if(!strcmp(op,"start")) {
        struct start *s=o->starts;
        while(s && strcmp(s->peer,peer))s=s->next;
        if(!s) {
            s=calloc(1,sizeof(*s));
            if(s) {
                s->peer=strdup(peer);
                s->next=o->starts;
                o->starts=s;
            }
        }
        if(!s || !s->peer)fail(o,"Cannot start OTR");
        else {
            add(o,1,peer,"?OTRv3?");
            add(o,3,"","OTRv3 negotiation started; plaintext sends are blocked");
        }
    }
    else if(!strcmp(op,"forget")) {
        struct start **link=&o->starts;
        while(*link && strcmp((*link)->peer,peer))link=&(*link)->next;
        if(*link) {
            struct start *s=*link;
            *link=s->next;
            free(s->peer);
            free(s);
        }
    }
    else if(!strcmp(op,"stop"))otrl_message_disconnect_all_instances(o->us,&ops,o,account,protocol,peer);
    else if(!strcmp(op,"status"))status(o,ctx);
    else if(!strcmp(op,"verify")) {
        if(!ctx || ctx->msgstate!=OTRL_MSGSTATE_ENCRYPTED || ctx->protocol_version!=3 || !ctx->active_fingerprint)fail(o,"No encrypted OTRv3 session to verify");
        else {
            char human[45],compact[41];
            otrl_privkey_hash_to_human(human,ctx->active_fingerprint->fingerprint);
            int n=0;
            for(int i=0;human[i];i++)if(human[i]!=' ')compact[n++]=human[i];
            compact[n]=0;
            if(strcmp(compact,text))fail(o,"Fingerprint does not match the active peer key; trust was not changed");
            else {
                char *old=strdup(ctx->active_fingerprint->trust?ctx->active_fingerprint->trust:"");
                if(!old)fail(o,"Cannot update fingerprint trust");
                else {
                    otrl_context_set_trust(ctx->active_fingerprint,"verified");
                    if(save(o,"fingerprints",1)) {
                        otrl_context_set_trust(ctx->active_fingerprint,old);
                        fail(o,"Cannot save fingerprint trust");
                    }
                    else status(o,ctx);
                    free(old);
                }
            }
        }
    }
    else if(!strcmp(op,"send")) {
        if(!ctx || ctx->msgstate!=OTRL_MSGSTATE_ENCRYPTED || ctx->protocol_version!=3)fail(o,"OTR negotiation is incomplete; message was not sent");
        else if(!ctx->active_fingerprint || !otrl_context_is_fingerprint_trusted(ctx->active_fingerprint))fail(o,"OTR fingerprint is unverified; compare it out of band and use /otr verify before sending");
        else {
            char *msg=NULL;
            gcry_error_t err=otrl_message_sending(o->us,&ops,o,account,protocol,peer,ctx->their_instance,text,NULL,&msg,OTRL_FRAGMENT_SEND_ALL,NULL,NULL,NULL);
            if(err)fail(o,"OTR encryption failed; message was not sent");
            otrl_message_free(msg);
        }
    }
    else if(!strcmp(op,"receive")) {
        if(strlen(text)>510) {
            fail(o,"Oversized OTR frame discarded");
            return 1;
        }
        // A fragment with a third identifier belongs to a protocol version this
        // build does not speak. Ignore it instead of reading it as a v3 fragment.
        if(!strncmp(text,"?OTR|",5)) {
            int pipes=0;
            for(const char *p=text;*p && *p!=',';p++)if(*p=='|')pipes++;
            if(pipes==3)return 0;
        }
        unsigned int fi=0,fn=0,si=0,ri=0;
        if(!strncmp(text,"?OTR|",5) && (sscanf(text,"?OTR|%x|%x,%u,%u,",&si,&ri,&fi,&fn)!=4 || !fi || fi>fn || fn>512)) {
            fail(o,"Invalid or oversized OTR fragmentation");
            return 1;
        }
        int contexts=0;
        for(ConnContext *c=o->us->context_root;c;c=c->next)contexts++;
        if(contexts>=128) {
            fail(o,"OTR session instance limit reached");
            return 1;
        }
        // Simultaneous query messages otherwise initiate two crossed libotr AKEs.
        // Only one peer answers that first crossed query; all cryptographic messages
        // are still handled exclusively by libotr.
        if(otrl_proto_message_type(text)==OTRL_MSGTYPE_QUERY) {
            struct start **link=&o->starts;
            while(*link && strcmp((*link)->peer,peer))link=&(*link)->next;
            if(*link) {
                struct start *s=*link;
                *link=s->next;
                free(s->peer);
                free(s);
                if(*o->nick && strcmp(o->nick,peer)<0)return 0;
            }
        }
        if(otrl_proto_message_type(text)!=OTRL_MSGTYPE_QUERY) {
            struct start **link=&o->starts;
            while(*link && strcmp((*link)->peer,peer))link=&(*link)->next;
            if(*link) {
                struct start *s=*link;
                *link=s->next;
                free(s->peer);
                free(s);
            }
        }
        char *msg=NULL;
        OtrlTLV *tlvs=NULL;
        ConnContext *received=NULL;
        int ignore=otrl_message_receiving(o->us,&ops,o,account,protocol,peer,text,&msg,&tlvs,&received,NULL,NULL);
        if(!ignore && msg && received && received->protocol_version==3 && received->msgstate==OTRL_MSGSTATE_ENCRYPTED) {
            add(o,2,peer,msg);
            if(!received->active_fingerprint || !otrl_context_is_fingerprint_trusted(received->active_fingerprint))add(o,3,"","Received encrypted message from an UNVERIFIED OTR fingerprint");
        }
        otrl_message_free(msg);
        otrl_tlv_free(tlvs);
    }
    else if(!strcmp(op,"poll"))otrl_message_poll(o->us,&ops,o);
    else fail(o,"Unknown OTR operation");
    return o->failed;
}

//go:build libotrng && cgo

// Optional OTRv4 adapter. All protocol and curve operations belong to libotr-ng.
#include "bridge_v3.h"
#include <stdlib.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>
#include <fcntl.h>
#include <time.h>
#include <libotr/b64.h>
#include <libotr/privkey.h>
#define OTRNG_PERSISTENCE_PRIVATE
#include <libotr-ng/messaging.h>
#include <libotr-ng/persistence.h>
#include <libotr-ng/alloc.h>
#include <libotr-ng/serialize.h>
#include <libotr-ng/client_orchestration.h>
struct irkki_otr {
    irkki_otr_v3 *v3;
    otrng_global_state_s *gs;
    otrng_client_s *client;
    char *dir,*nick;
    int failed,budget,count;
    time_t profile_checked;
    irkki_otr_packet *head,**tail;
};
// Go serializes every native call. C callbacks never enter Go or Lua.
static irkki_otr *active;
static const otrng_client_id_s identity= {
    .protocol="irc",.account="irkki"
};
static void add(irkki_otr *o,int kind,const char *peer,const char *text) {
    if(++o->count>512) {
        o->failed=1;
        return;
    }
    irkki_otr_packet *p=calloc(1,sizeof(*p));
    if(!p) {
        o->failed=1;
        return;
    }
    p->kind=kind;
    p->peer=strdup(peer?peer:"");
    p->text=strdup(text?text:"");
    if(!p->peer || !p->text) {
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
    while(o->head) {
        irkki_otr_packet *p=o->head;
        o->head=p->next;
        free(p->peer);
        free(p->text);
        free(p);
    }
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
typedef otrng_result (*writer)(const otrng_global_state_s *,FILE *);
static int save(const char *name,writer write,int export_identity) {
    irkki_otr *o=active;
    char tmpname[80];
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
    int bad=(export_identity?otrng_client_export_v4_identity(o->client,f):write(o->gs,f))!=OTRNG_SUCCESS;
    if(ferror(f) || fflush(f) || fsync(fd))bad=1;
    if(fclose(f))bad=1;
    if(!bad && rename(tmp,dest))bad=1;
    if(bad)unlink(tmp);
    free(tmp);
    free(dest);
    return bad?-1:0;
}
static otrng_client_id_s read_id(FILE *f) {
    char line[80];
    otrng_client_id_s empty= {
        0
    };
    if(!fgets(line,sizeof(line),f) || strcmp(line,"irc:irkki\n"))return empty;
    return identity;
}
typedef otrng_result (*reader)(otrng_global_state_s *,FILE *,otrng_client_id_s(*)(FILE*));
static void load(const char *name,reader read) {
    char *p=path(active,name);
    if(!p) {
        fail(active,"OTR allocation failed");
        return;
    }
    FILE *f=fopen(p,"r");
    free(p);
    if(!f)return;
    if(read(active->gs,f,read_id)!=OTRNG_SUCCESS)fail(active,"Cannot load OTRv4 storage");
    fclose(f);
}
static void noop(otrng_client_s *c) {
    (void)c;
}
static void missing_v3(otrng_client_s *c) {
    (void)c;
    fail(active,"OTRv3 identity unavailable");
}
static void store_identity(otrng_client_s *c) {
    if(c->keypair && c->forging_key && save("identity-v4",NULL,1))fail(active,"Cannot save OTRv4 identity");
}
static void create_key(otrng_client_s *c) {
    if(!otrng_global_state_generate_private_key(c->global_state,c->client_id))fail(active,"Cannot generate OTRv4 identity");
    store_identity(c);
}
static void create_forging(otrng_client_s *c) {
    if(!otrng_global_state_generate_forging_key(c->global_state,c->client_id))fail(active,"Cannot generate OTRv4 forging key");
    store_identity(c);
}
static void create_instag(otrng_client_s *c) {
    char *p=path(active,"instags.tmp"),*dest=path(active,"instags");
    if(!p || !dest) {
        free(p);
        free(dest);
        fail(active,"Cannot allocate instance tag path");
        return;
    }
    int fd=open(p,O_CREAT|O_EXCL|O_RDWR,0600);
    if(fd<0) {
        free(p);
        free(dest);
        fail(active,"Cannot create OTR instance tag");
        return;
    }
    FILE *f=fdopen(fd,"w+");
    int bad=!f;
    if(f) {
        if(otrl_instag_generate_FILEp(c->global_state->user_state_v3,f,"irkki","irc"))bad=1;
        if(fflush(f)||fsync(fd))bad=1;
        if(fclose(f))bad=1;
    }
    else close(fd);
    if(!bad && rename(p,dest))bad=1;
    if(bad) {
        unlink(p);
        fail(active,"Cannot persist OTR instance tag");
    }
    free(p);
    free(dest);
}
static void store_profile(otrng_client_s *c) {
    if(c->client_profile && save("profile-v4",otrng_global_state_client_profile_write_to,0))fail(active,"Cannot save OTRv4 profile");
}
static void load_profile(otrng_client_s *c) {
    (void)c;
    load("profile-v4",otrng_global_state_client_profile_read_from);
}
static void create_profile(otrng_client_s *c) {
    if(!otrng_global_state_generate_client_profile(c->global_state,c->client_id))fail(active,"Cannot generate OTRv4 profile");
    store_profile(c);
}
static void store_prekey(otrng_client_s *c) {
    if(c->prekey_profile && save("prekey-profile-v4",otrng_global_state_prekey_profile_write_to,0))fail(active,"Cannot save OTRv4 profile");
}
static void load_prekey(otrng_client_s *c) {
    (void)c;
    load("prekey-profile-v4",otrng_global_state_prekey_profile_read_from);
}
static void create_prekey(otrng_client_s *c) {
    if(!otrng_global_state_generate_prekey_profile(c->global_state,c->client_id))fail(active,"Cannot generate OTRv4 profile");
    store_prekey(c);
}
static void store_exp_profile(otrng_client_s *c) {
    if(c->exp_client_profile && save("profile-expired-v4",otrng_global_state_expired_client_profile_write_to,0))fail(active,"Cannot save expired OTRv4 profile");
}
static void load_exp_profile(otrng_client_s *c) {
    (void)c;
    load("profile-expired-v4",otrng_global_state_expired_client_profile_read_from);
}
static void store_exp_prekey(otrng_client_s *c) {
    if(c->exp_prekey_profile && save("prekey-expired-v4",otrng_global_state_expired_prekey_profile_write_to,0))fail(active,"Cannot save expired OTRv4 prekey profile");
}
static void load_exp_prekey(otrng_client_s *c) {
    (void)c;
    load("prekey-expired-v4",otrng_global_state_expired_prekey_profile_read_from);
}
static void store_fp(otrng_client_s *c) {
    (void)c;
    if(save("fingerprints-v4",otrng_global_state_fingerprints_v4_write_to,0))fail(active,"Cannot save OTRv4 fingerprints");
}
static void load_fp(otrng_client_s *c) {
    (void)c;
    load("fingerprints-v4",otrng_global_state_fingerprints_v4_read_from);
}
static otrng_policy_s policy(otrng_client_s *c) {
    (void)c;
    otrng_policy_s p= {
        .allows=OTRNG_ALLOW_V34,.type=OTRNG_REQUIRE_ENCRYPTION
    };
    return p;
}
static otrng_shared_session_state_s shared(const otrng_s *conv) {
    const char *one=active->nick,*two=conv->peer;
    if(strcmp(one,two)>0) {
        const char *tmp=one;
        one=two;
        two=tmp;
    }
    otrng_shared_session_state_s s= {
        .identifier1=otrng_xstrdup(one),.identifier2=otrng_xstrdup(two),.password=NULL
    };
    return s;
}
static void error_message(otrng_error_event ev,string_p *text,const otrng_s *conv) {
    (void)ev;
    (void)conv;
    *text=NULL;
    add(active,3,"","OTRv4 protocol error; message was not delivered");
}
static void handle_event(otrng_msg_event ev) {
    if(ev==OTRNG_MSG_EVENT_ENCRYPTION_ERROR || ev==OTRNG_MSG_EVENT_INVALID_MSG)add(active,3,"","OTRv4 protocol error; message was not delivered");
}
static void fingerprint_seen(const otrng_fingerprint fp,const otrng_s *conv) {
    // Pin trust to both the fingerprint and the IRC nickname. The library's
    // by-fingerprint lookup alone can return another nickname's entry.
    if(conv->client->fingerprints) {
        for(list_element_s *el=conv->client->fingerprints->fps;el;el=el->next) {
            otrng_known_fingerprint_s *known=el->data;
            if(!strcmp(known->username,conv->peer) && !memcmp(known->fp,fp,FPRINT_LEN_BYTES))return;
        }
    }
    otrng_fingerprint_add(conv->client,fp,conv->peer,otrng_false);
    store_fp(conv->client);
}
static otrng_known_fingerprint_s *current_fp(const otrng_s *conv) {
    if(!conv->their_client_profile || !conv->client->fingerprints)return NULL;
    otrng_fingerprint expected;
    if(!otrng_serialize_fingerprint(expected,conv->their_client_profile->long_term_pub_key,conv->their_client_profile->forging_pub_key))return NULL;
    for(list_element_s *el=conv->client->fingerprints->fps;el;el=el->next) {
        otrng_known_fingerprint_s *fp=el->data;
        if(!strcmp(fp->username,conv->peer) && !memcmp(fp->fp,expected,sizeof(expected)))return fp;
    }
    return NULL;
}
static void status(irkki_otr *o,otrng_conversation_s *conv) {
    char own[126],peer[126],line[440];
    otrng_fingerprint fp;
    if(otrng_client_get_our_fingerprint(fp,o->client)) {
        otrng_fingerprint_hash_to_human(own,fp,sizeof(fp));
        snprintf(line,sizeof(line),"Your OTRv4 fingerprint: %s",own);
        add(o,3,"",line);
    }
    if(conv && conv->conn->running_version==4 && otrng_conversation_is_encrypted(conv)) {
        otrng_known_fingerprint_s *known=current_fp(conv->conn);
        if(!known) {
            fail(o,"Missing active OTRv4 fingerprint");
            return;
        }
        otrng_fingerprint_hash_to_human(peer,known->fp,sizeof(known->fp));
        snprintf(line,sizeof(line),"OTRv4 with %s: %s; peer fingerprint: %s",conv->recipient,known->trusted?"verified":"UNVERIFIED (sending blocked; verify out of band)",peer);
        add(o,3,"",line);
    }
    else add(o,3,"","OTRv4 session is not encrypted; plaintext sends are blocked");
}
static void secure(const otrng_s *conv) {
    status(active,otrng_client_get_conversation(0,conv->peer,conv->client));
}
static void insecure(const otrng_s *conv) {
    (void)conv;
    add(active,3,"","OTR session ended; plaintext sends remain blocked");
}
static uint32_t expires(const otrng_s *conv) {
    (void)conv;
    return 3600;
}
static void wire(irkki_otr *o,const char *peer,const char *message) {
    if(!message || !*message)return;
    if(strncmp(message,"?OTR",4)) {
        fail(o,"OTRv4 attempted a non-protocol write");
        return;
    }
    if(strlen(message)<=(size_t)o->budget) {
        add(o,1,peer,message);
        return;
    }
    // Disconnect and expiry remove the conversation before returning their
    // final message. Its authenticated header still identifies both instances.
    unsigned char *decoded=NULL;
    size_t len=0;
    if(otrl_base64_otr_decode(message,&decoded,&len) || len<11 || decoded[0]!=0 || decoded[1]!=4) {
        free(decoded);
        fail(o,"Cannot read OTRv4 fragment header");
        return;
    }
    uint32_t sender=0,receiver=0;
    for(int i=0;i<4;i++) {
        sender=(sender<<8)|decoded[3+i];
        receiver=(receiver<<8)|decoded[7+i];
    }
    free(decoded);
    otrng_message_to_send_s pieces= {
        0
    };
    if(!otrng_fragment_message(o->budget,&pieces,sender,receiver,message)) {
        fail(o,"OTRv4 fragmentation failed");
        return;
    }
    for(int i=0;i<pieces.total;i++) {
        add(o,1,peer,pieces.pieces[i]);
        otrng_free(pieces.pieces[i]);
    }
    otrng_free(pieces.pieces);
}
static void inject(const otrng_s *conv,string_p message) {
    wire(active,conv->peer,message);
    otrng_free(message);
}
static const otrng_client_callbacks_s callbacks= {
    .create_instag=create_instag,.create_privkey_v3=missing_v3,.create_privkey_v4=create_key,.create_forging_key=create_forging, .create_client_profile=create_profile,.create_prekey_profile=create_prekey, .store_expired_client_profile=store_exp_profile,.load_expired_client_profile=load_exp_profile, .store_expired_prekey_profile=store_exp_prekey,.load_expired_prekey_profile=load_exp_prekey, .load_privkey_v4=noop,.load_privkey_v3=noop,.load_forging_key=noop, .store_privkey_v4=store_identity,.store_forging_key=store_identity,.store_privkey_v3=noop, .load_client_profile=load_profile,.load_prekey_profile=load_prekey, .store_client_profile=store_profile,.store_prekey_profile=store_prekey, .load_prekey_messages=noop,.store_prekey_messages=noop, .store_fingerprints_v4=store_fp,.load_fingerprints_v4=load_fp,.store_fingerprints_v3=noop,.load_fingerprints_v3=noop, .display_error_message=error_message,.handle_event=handle_event,.get_shared_session_state=shared, .fingerprint_seen=fingerprint_seen,.gone_secure=secure,.gone_insecure=insecure,.session_expiration_time_for=expires,.inject_message=inject,.define_policy=policy
};
irkki_otr *irkki_otr_new(const char *dir,const char *nick) {
    static int initialized;
    if(!initialized) {
        if(!otrng_init(otrng_false))return NULL;
        initialized=1;
    }
    irkki_otr *o=calloc(1,sizeof(*o));
    if(!o)return NULL;
    o->dir=strdup(dir);
    o->nick=strdup(nick);
    o->budget=80;
    o->tail=&o->head;
    active=o;
    o->v3=irkki_otr_v3_new(dir,nick);
    o->gs=otrng_global_state_new(&callbacks,otrng_false);
    if(!o->dir || !o->nick || !o->v3 || !o->gs) {
        irkki_otr_free(o);
        return NULL;
    }
    o->client=otrng_client_get(o->gs,identity);
    o->client->fragments_exp_time=120;
    o->gs->fingerprints_v3_loaded=otrng_true;
    char *p=path(o,"keys");
    if(!p || otrl_privkey_read(o->gs->user_state_v3,p))o->failed=1;
    free(p);
    p=path(o,"instags");
    if(p && access(p,F_OK)==0 && otrl_instag_read(o->gs->user_state_v3,p))o->failed=1;
    free(p);
    p=path(o,"identity-v4");
    FILE *f=p?fopen(p,"r"):NULL;
    free(p);
    if(f) {
        if(!otrng_client_import_v4_identity(o->client,f))o->failed=1;
        fclose(f);
    }
    else {
        create_key(o->client);
        create_forging(o->client);
    }
    // No prekey server is used: only interactive, online OTRv4 sessions.
    load_fp(o->client);
    load_profile(o->client);
    load_prekey(o->client);
    load_exp_profile(o->client);
    load_exp_prekey(o->client);
    otrng_client_ensure_correct_state(o->client);
    if(!otrng_client_verify_correct_state(o->client))o->failed=1;
    o->profile_checked=time(NULL);
    if(o->failed) {
        irkki_otr_free(o);
        return NULL;
    }
    return o;
}
void irkki_otr_free(irkki_otr *o) {
    if(!o)return;
    active=o;
    irkki_otr_clear(o);
    irkki_otr_v3_free(o->v3);
    if(o->gs)otrng_global_state_free(o->gs);
    free(o->dir);
    free(o->nick);
    free(o);
    active=NULL;
}
static void legacy(irkki_otr *o,const char *op,const char *peer,const char *text,int copy) {
    int bad=irkki_otr_v3_run(o->v3,op,peer,text,o->budget);
    for(irkki_otr_packet *p=irkki_otr_v3_packets(o->v3);p;p=p->next)if(copy)add(o,p->kind,p->peer,p->text);
    if(bad)o->failed=1;
    irkki_otr_v3_clear(o->v3);
}
static int version(const char *text) {
    if(!strncmp(text,"?OTRv",5)) {
        const char *end=strchr(text+5,'?');
        if(!end)return 0;
        for(const char *p=text+5;p<end;p++)if(*p=='4')return 4;
        for(const char *p=text+5;p<end;p++)if(*p=='3')return 3;
        return 0;
    }
    if(!strncmp(text,"?OTR|",5)) {
        int pipes=0;
        for(const char *p=text;*p && *p!=',';p++)if(*p=='|')pipes++;
        return pipes==3?4:pipes==2?3:0;
    }
    if(!strncmp(text,"?OTR:",5)) {
        unsigned char *decoded=NULL;
        size_t len=0;
        int result=0;
        if(!otrl_base64_otr_decode(text,&decoded,&len) && len>=2 && decoded[0]==0)result=decoded[1];
        free(decoded);
        return result;
    }
    return 0;
}
int irkki_otr_run(irkki_otr *o,const char *op,const char *peer,const char *text,int budget) {
    active=o;
    irkki_otr_clear(o);
    o->budget=budget;
    if(budget<64 || budget>450) {
        fail(o,"IRC budget is too small for OTR");
        return 1;
    }
    otrng_conversation_s *conv=otrng_client_get_conversation(0,peer,o->client);
    if(!strcmp(op,"nick")) {
        char *n=strdup(text);
        if(!n)fail(o,"Cannot update OTR nickname");
        else {
            free(o->nick);
            o->nick=n;
        }
        legacy(o,op,peer,text,1);
    }
    else if(!strcmp(op,"start")) {
        if(conv && otrng_conversation_is_encrypted(conv)) {
            char *msg=NULL;
            otrng_client_disconnect(&msg,peer,o->client);
            wire(o,peer,msg);
            otrng_free(msg);
        }
        legacy(o,"stop",peer,"",1);
        legacy(o,"start",peer,"",0);
        add(o,1,peer,"?OTRv34?");
        add(o,3,"","OTR negotiation started: prefer v4, allow v3; plaintext sends are blocked");
    }
    else if(!strcmp(op,"poll")) {
        if(time(NULL)-o->profile_checked>=3600) {
            otrng_client_ensure_correct_state(o->client);
            if(!otrng_client_verify_correct_state(o->client))fail(o,"Cannot renew OTRv4 profiles");
            o->profile_checked=time(NULL);
        }
        otrng_poll(o->gs);
        legacy(o,op,peer,text,1);
    }
    else if(!strcmp(op,"receive")) {
        int v=version(text);
        if(v==4) {
            if((!conv && otrng_list_len(o->client->conversations)>=64) || (conv && otrng_list_len(conv->conn->pending_fragments)>=8)) {
                fail(o,"OTRv4 session or fragment limit reached");
                return 1;
            }
            if(strlen(text)>510) {
                fail(o,"Oversized OTRv4 frame discarded");
                return 1;
            }
            int partial=0;
            if(!strncmp(text,"?OTR|",5)) {
                unsigned int id=0,s=0,r=0,k=0,n=0;
                if(sscanf(text,"?OTR|%x|%x|%x,%u,%u,",&id,&s,&r,&k,&n)!=5 || !k || k>n || n>512) {
                    fail(o,"Invalid OTRv4 fragmentation");
                    return 1;
                }
                partial=k<n; // the library answers false until the last piece is in
            }
            char *reply=NULL,*plain=NULL;
            otrng_bool ignore=otrng_false;
            if(!otrng_client_receive(&reply,&plain,text,peer,o->client,&ignore) && !partial)add(o,3,"","OTRv4 protocol message rejected");
            wire(o,peer,reply);
            otrng_free(reply);
            conv=otrng_client_get_conversation(0,peer,o->client);
            if(plain && !ignore && conv && conv->conn->running_version==4 && otrng_conversation_is_encrypted(conv)) {
                add(o,2,peer,plain);
                otrng_known_fingerprint_s *fp=current_fp(conv->conn);
                if(!fp || !fp->trusted)add(o,3,"","Received encrypted message from an UNVERIFIED OTR fingerprint");
            }
            otrng_free(plain);
        }
        else {
            if(conv && conv->conn->running_version==4 && conv->conn->state!=OTRNG_STATE_START && conv->conn->state!=OTRNG_STATE_NONE && conv->conn->state!=OTRNG_STATE_FINISHED) {
                add(o,3,"","OTRv3 downgrade ignored while OTRv4 is active; use /otr start to renegotiate");
            }
            else legacy(o,op,peer,text,1);
        }
    }
    else if(conv && conv->conn->running_version==4) {
        if(!strcmp(op,"status"))status(o,conv);
        else if(!strcmp(op,"stop")) {
            char *msg=NULL;
            if(!otrng_client_disconnect(&msg,peer,o->client))fail(o,"Cannot stop OTRv4");
            wire(o,peer,msg);
            otrng_free(msg);
        }
        else if(!strcmp(op,"verify")) {
            otrng_known_fingerprint_s *fp=current_fp(conv->conn);
            char expected[113];
            if(!otrng_conversation_is_encrypted(conv) || !fp)fail(o,"No encrypted OTRv4 session to verify");
            else {
                for(int i=0;i<56;i++)snprintf(expected+i*2,3,"%02X",fp->fp[i]);
                if(strcmp(text,expected))fail(o,"Fingerprint does not match the active OTRv4 key; trust was not changed");
                else {
                    otrng_bool old=fp->trusted;
                    fp->trusted=otrng_true;
                    store_fp(o->client);
                    if(o->failed)fp->trusted=old;
                    else status(o,conv);
                }
            }
        }
        else if(!strcmp(op,"send")) {
            otrng_known_fingerprint_s *fp=current_fp(conv->conn);
            if(!otrng_conversation_is_encrypted(conv) || !fp)fail(o,"OTRv4 negotiation is incomplete; message was not sent");
            else if(!fp->trusted)fail(o,"OTRv4 fingerprint is unverified; compare it out of band and use /otr verify before sending");
            else {
                char *msg=NULL;
                if(!otrng_client_send(&msg,text,peer,o->client))fail(o,"OTRv4 encryption failed");
                wire(o,peer,msg);
                otrng_free(msg);
            }
        }
        else fail(o,"Unknown OTR operation");
    }
    else legacy(o,op,peer,text,1);
    return o->failed;
}

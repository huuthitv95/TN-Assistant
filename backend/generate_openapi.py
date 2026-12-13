"""Deterministic OpenAPI source. No credentials or provider fixtures are emitted."""
import argparse
import json
from pathlib import Path

S={'type':'string'}; I={'type':'integer','format':'int64'}; B={'type':'boolean'}; O={'type':'object','additionalProperties':True}
def obj(props,required=()):return {'type':'object','properties':props,'required':list(required)}
def ref(name):return {'$ref':'#/components/schemas/'+name}
def arr(item):return {'type':'array','items':item}
schemas={
 'ErrorDetail':obj({'code':S,'message':S},['code','message']),
 'ErrorBody':obj({'error':ref('ErrorDetail')},['error']),
 'User':obj({'id':S,'name':S,'role':{'type':'string','enum':['admin','user','guest']},'username':S,'device_limit':I},['id','name','role']),
 'Device':obj({'id':S,'name':S,'user_id':S,'created_at':S,'capabilities':O},['id']),
 'AuthSession':obj({'access_token':S,'refresh_token':S,'expires_in':I,'user':ref('User'),'device':ref('Device')},['access_token','refresh_token','expires_in','user','device']),
 'Product':obj({'id':S,'name':S,'description':S,'price':I,'currency':S,'duration_days':I,'features':arr(S)},['id','name','price','currency','duration_days']),
 'Order':obj({'id':S,'user_id':S,'status':{'type':'string','enum':['pending','paid','failed','cancelled']},'product_id':S,'amount':I,'currency':S,'checkout_url':S,'sandbox':B,'created_at':S,'duplicate':B},['id','status','product_id','amount','currency','checkout_url','sandbox']),
 'Directive':{**obj({'type':S,'payload':{**O,'additionalProperties':False,'description':'TN-owned action payload. Unknown provider fields are rejected and never returned. PhoneCall uses either phone_number (+? and 3..15 digits) or contact_name (2..80 characters), resolved only on-device after explicit confirmation.','properties':{'utter_text':S,'text':S,'speech':S,'url':S,'query':S,'package_name':S,'phone_number':{'type':'string','pattern':'^\\+?[0-9]{3,15}$'},'contact_name':{'type':'string','minLength':2,'maxLength':80},'required':arr(S),'action_id':S,'command':S,'operator':{'type':'string','maxLength':64},'adjust_level':{'type':'number'},'adjust_percentage':{'type':'number'},'volume':{'type':'number'},'value':{'type':'number'},'duration':{'type':'number'},'delay':{'type':'number'},'pathUrl':S,'link':{'type':'string','format':'uri','description':'PlayerPodcast only accepts the authenticated same-origin /v1/news/managed/{id}/audio URL.'},'title':{'type':'string','maxLength':200},'wait_result':B,'timeout':{'type':'number'},'type':S,'data':{**O,'additionalProperties':False},'map':{**O,'additionalProperties':False}}}},['type','payload']),'description':'A requested device action, not evidence of execution. PlayerPodcast starts TN-managed licensed audio only; it does not claim playback completion until the Android player confirms it.'},
 'SourceCitation':obj({'title':S,'url':{'type':'string','format':'uri'}},['title','url']),
 'Confirmation':obj({'type':S,'summary':S,'expires_in_ms':I,'mode':{'type':'string','enum':['commands','tools']}},['type','summary','expires_in_ms','mode']),
 'AssistantResponse':obj({'session_id':S,'request_id':S,'conversation_id':S,'replayed':B,'confirmation_required':B,'confirmation_token':S,'confirmation':ref('Confirmation'),'source':S,'text':S,'utterance':S,'directives':arr(ref('Directive')),'sources':arr(ref('SourceCitation')),'provider_latency_ms':I},['session_id','text','utterance','directives','provider_latency_ms']),
 'SpeechEvent':obj({'type':{'type':'string','enum':['ready','partial','final','error']},'text':S,'request_id':S,'error':ref('ErrorDetail')},['type']),
 'SpeechResult':obj({'text':{**S,'description':'Speech text returned by the selected decode runtime. The field is present on successful decode; provider text is otherwise preserved as returned.'},'request_id':{**S,'description':'Gateway/provider request identifier when supplied by the selected decode runtime. Legacy providers may yield an empty value when upstream omits it.'},'provider_latency_ms':{**I,'description':'Provider or gateway-measured latency in milliseconds when supplied by the selected decode runtime. This field may be returned by legacy, independent, or local-worker paths.'},'source':{'type':'string','description':'Decode source reported by the selected runtime, such as deepgram or tn_asr, when available. Omitted when unavailable.'},'language':{'type':'string','description':'Language reported by the selected local worker or decode provider when available. Omitted when unavailable.'}},['text']),
 'TTSResult':obj({'url':S,'mime_type':S,'provider_latency_ms':I},['url','provider_latency_ms']),
 'Entitlement':obj({'id':S,'product_id':S,'source':S,'starts_at':S,'expires_at':S,'duplicate':B},['id']),
 'LocalPremium':obj({'enabled':B,'local':B,'user_id':S,'upstream_granted':B,'starts_at':S,'expires_at':S},['enabled','local','user_id','upstream_granted']),
 'AccountPlan':obj({'kind':{'type':'string','enum':['basic','premium','admin']},'expires_at':{'type':'string','format':'date-time','nullable':True},'server_time':{'type':'string','format':'date-time'}},['kind','expires_at','server_time']),
 'Me':obj({'user':ref('User'),'device':ref('Device'),'entitlements':arr(ref('Entitlement')),'premium_features':{**O,'description':'Effective TN capabilities. A stored admin role grants every TN Premium capability; other accounts require active catalog entitlements. This does not grant paid upstream access or imply provider readiness.'},'local_premium':ref('LocalPremium'),'account_plan':ref('AccountPlan'),'device_limit':I},['user','device','entitlements','device_limit']),
 'Settings':obj({'map_package':S,'music_package':S,'video_package':S,'tv_package':S,'radio_package':S,'media_package':S,'conversation_idle_timeout_ms':{'type':'integer','enum':[5000,10000,15000,30000,60000],'default':10000},'command_end_silence_ms':{'type':'integer','enum':[500,1000,1500,2000,3000],'default':1000},'ai_mode':{'type':'string','enum':['commands','qa','tools'],'description':'Basic commands; Premium defaults qa. tools is opt-in.'},'wake_word_enabled':{'type':'boolean','default':False,'description':'Requires an active Premium wake_word entitlement to enable.'},'wake_word_data_sharing':{'type':'boolean','default':False,'description':'Preference for sharing wake-word usage data, separate from microphone activation.'},'welcome_enabled':B,'volume':I,'traffic_enabled':B,'traffic_warning_mode':{'type':'string','enum':['none','display','sound','voice']},'traffic_overspeed_offset':{'type':'integer','enum':[-5,0,5]},'traffic_always_on_map':B,'private_mode':B}),
 'HistoryEntry':obj({'id':S,'kind':S,'text':S,'result':O,'created_at':S},['id','kind','text']),
 'Content':obj({'id':S,'kind':S,'title':S,'body':S,'url':S,'published':B},['id','kind','title']),
 'Diagnostic':obj({'id':S,'kind':S,'message':S,'details':O,'user_id':S,'created_at':S},['id','kind','message']),
 'Release':obj({'id':S,'available':B,'application_id':S,'version_code':I,'version_name':S,'url':S,'sha256':S,'min_sdk':I,'notes':S,'published':B}),
 'Link':obj({'code':S,'status':S,'expires_at':S,'qr_payload':S,'source':S,'reauth_required':B},['code','expires_at']),
 'ActivationCode':obj({'id':S,'code':S,'product_id':S,'uses':I,'expires_at':S,'created_at':S},['id','code','product_id','uses']),
 'ActivationCodeUpdate':obj({'id':S,'uses':I},['id','uses']),
 'Provider':obj({'mode':{'type':'string','enum':['legacy_tn','generic']},'url':S,'stream_url':S,'token_env':S,'device_token_env':S,'api_key_env':S,'secret_env':S,'uid':S,'client_app_type':S,'version':S,'header_env':{'type':'object','additionalProperties':S},'options':O,'configured':B},['mode','url']),
 'Providers':obj({k:ref('Provider') for k in ['asr','nlu','tts','zalo','traffic','wake_word','driving','action_log','welcome']}),
 'Health':obj({'status':S,'sandbox':B,'providers':O},['status','sandbox','providers']),
 'Readiness':obj({'ready':B,'status':S,'revision':I,'generation':I,'checks':O,'external_dependencies':arr(S)}),
 'GuestRequest':obj({'device_id':S,'device_name':S},['device_id','device_name']),
 'LoginRequest':obj({'username':S,'password':S,'device_id':{'type':'string','minLength':8,'maxLength':128,'description':'Optional device binding. When supplied, device_name is also required.'},'device_name':{'type':'string','minLength':1,'maxLength':240,'description':'Optional device name. Ignored unless device_id is supplied; when device_id is supplied, this field is required.'}},['username','password']),

 'RefreshRequest':obj({'refresh_token':S},['refresh_token']),
 'ZaloStartRequest':obj({'device_id':{'type':'string','minLength':8,'maxLength':128},'device_name':{'type':'string','minLength':1,'maxLength':256}},['device_id','device_name']),
 'ZaloStartResponse':obj({'url':{'type':'string','format':'uri','description':'Official Zalo authorization URL with PKCE challenge and state. Never contains client_proof or app secret.'},'qr_payload':{'type':'string','format':'uri','description':'Same-origin HTTPS TN pairing page to encode as a QR code.'},'user_code':{'type':'string','pattern':'^[0-9]{6}$','description':'Short confirmation code shown on both TN Assistant and the pairing page.'},'state':{'type':'string','minLength':43,'maxLength':43},'client_proof':{'type':'string','minLength':43,'maxLength':43,'description':'Keep only in the initiating client until completion. Never log or place in a browser URL.'},'callback_url':{'type':'string','format':'uri'},'expires_in':{'type':'integer','enum':[600]}},['url','qr_payload','user_code','state','client_proof','callback_url','expires_in']),
 'ZaloStatusRequest':obj({'state':{'type':'string','minLength':43,'maxLength':43},'client_proof':{'type':'string','minLength':43,'maxLength':43},'device_id':{'type':'string','minLength':8,'maxLength':128}},['state','client_proof','device_id']),
 'ZaloStatusResponse':obj({'status':{'type':'string','enum':['pending','authorized','denied','expired']}},['status']),
 'ZaloCompleteRequest':obj({'state':{'type':'string','minLength':43,'maxLength':43},'client_proof':{'type':'string','minLength':43,'maxLength':43},'device_id':{'type':'string','minLength':8,'maxLength':128},'code':{'type':'string','minLength':1,'maxLength':4096,'description':'Authorization code received at the registered callback; may be omitted only after the backend callback has stored the same code.'}},['state','client_proof','device_id']),
 'AssistantRequest':obj({'text':S,'session_id':S,'request_id':S,'conversation_id':S,'mode':{'type':'string','enum':['commands','qa','tools']},'confirmation_token':S,'device_id':S,'lat':{'type':'number'},'lon':{'type':'number'},'managed_news_id':{'type':'string','pattern':'^[0-9a-f]{48}$','description':'Optional selected TN-managed news item ID. The server validates publication, audio readiness and Premium entitlement before emitting PlayerPodcast.'},'timezone':{'type':'string','description':'Optional IANA or fixed-offset timezone used by independent-runtime basic alert/time commands; those commands reject invalid values. Legacy/provider-backed command handling retains its existing timezone behavior.'},'client_capabilities':{'type':'object','additionalProperties':{'type':'boolean'},'description':'Optional client feature flags. Observed flags include basic_alerts, player_podcast and wake_action_speech. The server must not emit a PlayerPodcast directive when player_podcast is absent or false.'},'asr_request_id':S,'session_state':S},['text']),
 'SpeechStart':obj({'type':{'type':'string','enum':['start']},'session_id':S,'sample_rate':I,'channels':I,'encoding':S},['type','session_id','sample_rate','channels','encoding']),
 'OK':obj({'ok':B},['ok']),
 'DeviceEventRequest':obj({'event_id':{'type':'string','minLength':1,'maxLength':128,'pattern':'^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$'},'kind':{'type':'string','minLength':1,'maxLength':64,'pattern':'^[a-z][a-z0-9_.-]{0,63}$'},'occurred_at':{'type':'string','format':'date-time'},'data':{'type':'object','additionalProperties':True,'description':'Serialized event data is limited to 32 KiB.'}},['event_id','kind','occurred_at','data']),
 'DeviceActionResultRequest':obj({'request_id':{'type':'string','minLength':1,'maxLength':128,'pattern':'^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$'},'action_id':{'type':'string','minLength':1,'maxLength':128,'pattern':'^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$'},'result':{'type':'string','enum':['success','failed','unsupported','cancelled','completed']},'details':{'type':'object','additionalProperties':True,'description':'Serialized details are limited to 16 KiB.'}},['request_id','action_id','result']),
}
schemas['LoginRequest']['oneOf']=[
 {'required':['username','password'],'not':{'required':['device_id']}},
 {'required':['username','password','device_id','device_name']},
]
schemas['AIProvider']=obj({'id':S,'kind':{'type':'string','enum':['gemini','claude','openai','perplexity','custom']},'model':S,'endpoint':S,'enabled':B,'priority':I,'max_requests_per_day':I,'max_output_tokens':I,'api_key':{'type':'string','writeOnly':True,'description':'Replacement key; omitted or empty preserves key only for unchanged identity and endpoint.'},'key_configured':{'type':'boolean','readOnly':True},'project_alias':S,'quota_group':S,'free_tier_verified':B},['id','kind','model','enabled'])
ai_request_identifier={'type':'string','minLength':1,'maxLength':100,'pattern':'^[a-zA-Z0-9_.-]{1,100}$'}
legacy_action_identifier={'type':'string','minLength':1,'maxLength':128,'pattern':'^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$'}
schemas['Settings']['properties']['agent_voice']={'type':'string','enum':['south','north'],'default':'south','description':'Optional saved assistant voice choice. Settings responses show south when no valid saved choice exists; omission from PUT preserves the saved choice and does not persist this response default. With TN_TTS_PROVIDER=original, independent POST /v1/tts uses saved south as speaker 5 and north as speaker 11. Missing or invalid saved choice retains the configured provider speaker; other TTS providers and managed-news synthesis keep their existing voice configuration.'}
schemas['Probe']=obj({'status':S,'checked_at':S,'latency_ms':I,'code':S},['status'])
schemas['ProviderState']=obj({'quota_group':S,'requests_reserved':I,'local_daily_limit':I,'usage_day':S,'reset_timezone':S,'cooldown_until':S,'probe':ref('Probe')},['quota_group'])
schemas['AIProviders']=obj({'providers':arr(ref('AIProvider')),'revision':I,'independent':B,'states':{'type':'object','additionalProperties':ref('ProviderState')}},['providers'])
schemas['LocationAddress']=obj({'lat':{'type':'number','minimum':-90,'maximum':90},'lon':{'type':'number','minimum':-180,'maximum':180},'name':S,'fullAddress':S},['lat','lon'])
schemas['LocationParserResult']=obj({'lat':{'type':'number','minimum':-90,'maximum':90},'lon':{'type':'number','minimum':-180,'maximum':180},'name':S,'address':S,'type':S,'is_closed':B,'rating':{'type':'number','minimum':0,'maximum':5}},['lat','lon'])
schemas['LocationParserResult']['additionalProperties']=False
schemas['AssistantLocationRequest']=obj({'request_id':ai_request_identifier,'action_id':legacy_action_identifier,'operation':{'type':'string','enum':['address','gg_parser']},'parser_result':ref('LocationParserResult')},['request_id','action_id','operation'])
schemas['AssistantLocationRequest']['additionalProperties']=False
schemas['AssistantLocationResponse']=obj({'request_id':S,'action_id':S,'operation':{'type':'string','enum':['address','gg_parser']},'status':{'type':'string','enum':['resolved','speech']},'replayed':B,'address':ref('LocationAddress'),'direction':O,'speech':O},['request_id','action_id','operation','status','replayed'])
traffic_violation_fields=['dateTime','location','offence','amount','status']
schemas['TrafficViolationRow']=obj({key:{'type':'string','maxLength':2000} for key in traffic_violation_fields})
schemas['TrafficViolationRow']['additionalProperties']=False
schemas['TrafficViolationRow']['anyOf']=[{'required':[key]} for key in traffic_violation_fields]
schemas['TrafficCheckResponse']=obj({'violations':{**arr(ref('TrafficViolationRow')),'maxItems':500}},['violations']); schemas['TrafficCheckResponse']['additionalProperties']=False
schemas['TrafficStatusResponse']=obj({'status':{'type':'string','minLength':1,'maxLength':256}},['status']); schemas['TrafficStatusResponse']['additionalProperties']=False
schemas['TrafficConfig']=obj({'enabled':B,'configured':B,'status':{'type':'string','enum':['AVAILABLE','PARTIAL','NOT_READY','DISABLED']},'reason':S},['enabled','configured','status','reason'])
schemas['AssistantTrafficUploadRequest']=obj({'request_id':ai_request_identifier,'action_id':legacy_action_identifier,'violations':{'type':'array','items':ref('TrafficViolationRow'),'maxItems':500}},['request_id','action_id','violations'])
schemas['AssistantTrafficUploadRequest']['additionalProperties']=False
schemas['AssistantTrafficUploadResponse']=obj({'request_id':S,'action_id':S,'status':{'type':'string','enum':['submitted']},'transport_ack':B,'replayed':B},['request_id','action_id','status','transport_ack','replayed'])
for name in ['User','Device','Product','Order','HistoryEntry','Content','Diagnostic','Release','ActivationCode']:
 schemas[name+'List']=obj({'items':arr(ref(name))},['items'])
paths={}
def route(path,method,result='OK',request=None,public=False,status='200',description='',extra_responses=None,security=None):
 response=ref(result) if isinstance(result,str) else result
 error=lambda text:{'description':text,'content':{'application/json':{'schema':ref('ErrorBody')}}}
 operation={'operationId':method+'_'+path.strip('/').replace('/','_').replace('{','').replace('}','').replace('-','_'),'description':description,'responses':{status:{'description':'Success','content':{'application/json':{'schema':response}}},'400':error('Invalid request'), '401':error('Missing, expired, or revoked token'), '403':error('Role or ownership denied'), '503':error('Provider unavailable or not configured')}}
 if extra_responses:
  operation['responses'].update({code:error(text) for code,text in extra_responses.items()})
 if public:operation['security']=[]
 if security is not None:operation['security']=security
 if path.startswith('/v1/admin/') and not public:operation['security']=[{'bearerAuth':[]}]
 if request:operation['requestBody']={'required':True,'content':{'application/json':{'schema':ref(request) if isinstance(request,str) else request}}}
 params=[]
 for part in path.split('/'):
  if part.startswith('{'):params.append({'name':part[1:-1],'in':'path','required':True,'schema':S})
 if params:operation['parameters']=params
 paths.setdefault(path,{})[method]=operation
def binary_route(path,method,description,media_types=('audio/wav','audio/mpeg'),extra_responses=None,range_headers=True):
 route(path,method,{'type':'string','format':'binary'},description=description,extra_responses=extra_responses)
 operation=paths[path][method]
 success_headers={'Content-Length':{'schema':I}}
 if range_headers:
  success_headers.update({'Accept-Ranges':{'schema':S},'Cache-Control':{'schema':S}})
 binary_content={mime:{'schema':{'type':'string','format':'binary'}} for mime in media_types}
 operation['responses']['200']={'description':'Binary media; HEAD returns headers and an empty body.','headers':success_headers,'content':binary_content}
 operation['responses']['206']={'description':'Satisfiable single-range binary response; HEAD returns headers and an empty body.','headers':{**success_headers,'Content-Range':{'schema':S}},'content':binary_content}
 operation['responses']['416']={'description':'Valid but unsatisfiable range.','headers':{'Content-Range':{'schema':S},'Content-Length':{'schema':I}},'content':{}}
 return operation

def delegated_download(path,method,description):
 route(path,method,{'type':'string','format':'binary'},public=True,description=description,extra_responses={'404':'File not found'})
 operation=paths[path][method]
 for status in ['400','401','403','503']:
  operation['responses'].pop(status,None)
 operation['responses']['200']={'description':'Delegated file response; behavior is determined by net/http.ServeFile.'}
 operation['responses']['404']={'description':'File not found'}
 return operation

def managed_news_binary(path,method,description,extra_responses=None):
 route(path,method,{'type':'string','format':'binary'},description=description,extra_responses=extra_responses)
 operation=paths[path][method]
 operation['security']=[{'bearerAuth':[]}]
 binary_content={mime:{'schema':{'type':'string','format':'binary'}} for mime in ('audio/wav','audio/mpeg')}
 operation['responses']['200']={'description':'Private binary media; HEAD returns headers and an empty body.','headers':{'Content-Type':{'schema':S},'Cache-Control':{'schema':S}},'content':binary_content}
 operation['responses']['206']={'description':'Range response delegated to net/http.ServeContent; HEAD returns headers and an empty body.','headers':{},'content':binary_content}
 operation['responses']['416']={'description':'Unsatisfiable range response delegated to net/http.ServeContent.','headers':{},'content':{}}
 return operation
route('/v1/ready','get','Readiness',public=True,description='Public readiness metadata; returns 200 when the configured runtime is ready and 503 otherwise. Responses are JSON, no-store, and do not expose credentials.',extra_responses={'405':'Only GET is supported'})
paths['/v1/ready']['get']['responses']['503']={'description':'Runtime is not ready','content':{'application/json':{'schema':ref('Readiness')}}}
route('/v1/health','get','Health',public=True,description='Public no-store JSON health metadata; provider details are redacted.')
schemas['RegisterRequest']=obj({'username':{'type':'string','minLength':3,'maxLength':64,'pattern':'^[A-Za-z0-9][A-Za-z0-9_.-]{2,63}$','description':'3..64 ASCII letters, digits, dots, underscores or hyphens; the first character must be alphanumeric.'},'password':{'type':'string','minLength':10,'maxLength':72,'description':'At least 10 characters and at most 72 UTF-8 bytes.'},'name':{'type':'string','maxLength':240,'description':'Optional display name; an omitted or empty value defaults to username.'},'device_id':{'type':'string','minLength':8,'maxLength':128},'device_name':{'type':'string','minLength':1,'maxLength':240,'description':'Required when device_id is supplied; ignored when device_id is omitted.'}},['username','password'])
schemas['RegisterRequest']['oneOf']=[
 {'required':['username','password'],'not':{'required':['device_id']}},
 {'required':['username','password','device_id','device_name']},
]
schemas['RegisterRequest']['properties']['email']={'type':'string','maxLength':254,'format':'email','description':'Optional email address. Normalized (trimmed, lower-cased) and validated server-side; uniqueness is enforced case-insensitively with EMAIL_TAKEN at 409. When the auth configuration requires email, EMAIL_REQUIRED is returned at 400 for an omitted or blank address; when verification is required, registration leaves the address unverified until POST /v1/auth/verify-email completes.'}
schemas['EmailVerificationRequest']=obj({'user_id':S,'token':{'type':'string','maxLength':256}},['user_id','token'])
schemas['EmailResendRequest']=obj({'user_id':S},['user_id'])
schemas['AuthMethods']=obj({'registration':obj({'tn_account':B,'google':B,'zalo':B,'guest':B},['tn_account','google','zalo','guest']),'login':obj({'tn_account':B,'google':B,'zalo':B},['tn_account','google','zalo']),'tn_account_identifier':{'type':'string','enum':['username','email','username_or_email']}},['registration','login'])
schemas['GoogleStartRequest']=obj({'device_id':{'type':'string','minLength':8,'maxLength':128}},['device_id'])
schemas['GoogleStartResponse']=obj({'challenge':{'type':'string','minLength':32,'maxLength':64,'description':'Single-use nonce to embed as the ID-token nonce claim; consumed exactly once and expires in 10 minutes.'},'expires_in':{'type':'integer'}},['challenge','expires_in'])
schemas['GoogleCompleteRequest']=obj({'device_id':{'type':'string','minLength':8,'maxLength':128},'device_name':{'type':'string','minLength':1,'maxLength':240},'id_token':{'type':'string','maxLength':4096,'description':'The provider ID token (JWS compact serialization). Verified server-side; never treated as a TN access token.'},'challenge':{'type':'string','minLength':32,'maxLength':64}},['device_id','device_name','id_token','challenge'])
route('/v1/auth/register','post','AuthSession','RegisterRequest',description='Registration accepts an anonymous request or an authenticated guest upgrade. Device fields are optional; when device_id is supplied, device_name is required. Bearer authentication is optional; validation, credential, device-conflict, and replay outcomes use the JSON error envelope.',security=[{}, {'bearerAuth':[]}],extra_responses={'409':'Username or device ownership conflict'})
for name,req in [('guest','GuestRequest'),('login','LoginRequest'),('refresh','RefreshRequest')]:route('/v1/auth/'+name,'post','AuthSession',req,True)
route('/v1/auth/logout','post','OK','RefreshRequest',True)
route('/v1/auth/methods','get','AuthMethods',public=True,description='Public discovery of the authentication methods the server currently allows. The response lists registration and login availability per method (tn_account, google, zalo) plus guest registration and the configured TN-account login identifier; disabled methods are reported as disabled, never omitted.')
route('/v1/auth/verify-email','post','OK','EmailVerificationRequest',public=True,description='Complete email verification with a hashed one-time token. INVALID_VERIFICATION rejects a wrong token (attempt-capped), VERIFICATION_EXPIRED reports an expired or absent pending verification, and VERIFICATION_ATTEMPTS_EXCEEDED rate-limits brute force at 429.',extra_responses={'400':'INVALID_VERIFICATION','410':'Expired or absent pending verification','429':'VERIFICATION_ATTEMPTS_EXCEEDED'})
route('/v1/auth/resend-verification','post','OK','EmailResendRequest',public=True,description='Reissue a pending verification token. Requires a pending verification and the configured hourly resend limit; RESEND_LIMIT is returned at 429 when exceeded. EMAIL_DELIVERY_NOT_CONFIGURED is returned at 503 when no email provider is configured — the server never pretends delivery.',extra_responses={'409':None,'410':'No pending verification','429':'RESEND_LIMIT','503':'EMAIL_DELIVERY_NOT_CONFIGURED'})
route('/v1/auth/google/start','post','GoogleStartResponse','GoogleStartRequest',public=True,description='Begin claude-opus-5 Sign-In: issues a single-use challenge the client must embed as the ID-token nonce. GOOGLE_REGISTRATION_DISABLED or GOOGLE_LOGIN_DISABLED is returned at 403 when the auth configuration disables claude-opus-5.',extra_responses={'403':'Method disabled by auth configuration','503':'GOOGLE_NOT_CONFIGURED'})
route('/v1/auth/google/complete','post','AuthSession','GoogleCompleteRequest',public=True,description='Complete claude-opus-5 Sign-In. The backend verifies the RS256 signature against the provider JWKS, issuer, audience, expiration, and the issued one-time challenge nonce, then resolves the account by the stable claude-opus-5 sub identity. A matching email alone never merges accounts; a verified guest device may be upgraded in place. The ID token is never treated as a TN access token.',extra_responses={'400':'GOOGLE_CHALLENGE_INVALID (unknown, expired or replayed challenge)','401':'GOOGLE_TOKEN_INVALID / GOOGLE_TOKEN_EXPIRED / GOOGLE_NONCE_MISMATCH'})
route('/v1/capabilities','get',O,description='Authenticated account and runtime capability snapshot; scoped to the bearer account and current device/runtime.')
route('/v1/me','get','Me');route('/v1/me','delete')
route('/v1/devices','get','DeviceList');route('/v1/devices/{id}','delete')
route('/v1/settings','get','Settings',description='Authenticated account settings. agent_voice is south or north; south is the response fallback when no valid voice choice has been saved. Reading settings does not persist that fallback.')
route('/v1/settings','put','Settings','Settings',description='Authenticated partial settings update. agent_voice accepts only exact south or north strings; invalid values reject the entire update with INVALID_SETTINGS. Omitted agent_voice preserves the saved choice and does not select the response default.')
for path in ['config','welcome']:route('/v1/'+path,'get',O)
route('/v1/traffic/config','get','TrafficConfig',description='Authenticated traffic readiness snapshot. enabled is true only when managed data has passed an explicit coverage acceptance gate; configured and PARTIAL do not imply usable traffic.')
route('/v1/welcome/rule','get',O,description='Owner-scoped startup welcome rules from the configured provider. No fabricated rule fallback.')
driving_area_request=obj({
 'lat':{'type':'number','minimum':-90,'maximum':90},
 'lon':{'type':'number','minimum':-180,'maximum':180},
 'bearing':{'type':'number','minimum':0,'maximum':360,'exclusiveMaximum':True,'default':0,'nullable':True},
 'radius_m':{'type':'number','minimum':100,'maximum':2500},
},['lat','lon'])
schemas['DrivingAreaRequest']=driving_area_request
for area in ['speedlimit','speedcam']:
 driving_properties={
  'area':{'type':'string','enum':[area]},
  'data':arr(O),
  'provider_latency_ms':I,
  'provider':S,
  'coverage':S,
  'unknown_speed_records':I,
  'sources':arr(S),
  'attribution':S,
  'radius_m':{'type':'number'},
 }
 if area=='speedlimit':
  driving_properties.update({'road_candidates':arr(O),'road_candidates_complete':B,'road_candidates_version':I})
 driving_area_response=obj(driving_properties,['area','data'])
 route('/v1/driving/area/'+area,'post',driving_area_response,'DrivingAreaRequest',description='Authenticated driving area provider. Local Premium does not change upstream authorization. Requires location and provider configuration. INVALID_LOCATION and INVALID_RADIUS are rejected with 400; authentication failures return 401; FEATURE_NOT_AVAILABLE and DRIVING_PREMIUM_REQUIRED return 403; unknown areas return 404; provider response failures return 502; disabled, invalid, or unavailable provider configuration returns 503.',extra_responses={'404':'Unknown driving area','502':'Provider failure: DRIVING_PROVIDER_ERROR or PROVIDER_INVALID_RESPONSE'})
route('/v1/driving/log','post',O,O,description='Authenticated owner-scoped action-log gateway. logs contains either one encrypted media envelope (action_code 10; Basic allowed), one road envelope (12), or distinct road/feedback envelopes (12 and 30; driving_info Premium required). Media cannot be mixed with road/feedback. Each envelope requires log_content plus meta.content_format=encrypted_array and RSA-wrapped encryption_setting.iv/secret_key. Numeric lat/lon and session_key are required. Despite its legacy field name, client session_key is the current TN conversation ID, empty before the first assistant session. At each send the backend resolves the unexpired provider-issued NLU key bound to this owner, authenticated device, conversation and current compatible NLU provider identity. Missing, stale, foreign, private-mode or incompatible bindings send an empty upstream session; client strings are never passed through as provider credentials. Media uses the Original UNKNOWN location sentinel -1/-1 until an actual fix exists. Only the configured owner may use provider credentials; outer user_id/device_id and app_type follow the configured provider identity while ciphertext and encryption metadata stay unchanged. Provider response determines acknowledgment.')
route('/v1/car/models','get',obj({'items':arr(O)},['items']))
route('/v1/products','get','ProductList')
route('/v1/activation/redeem','post','Entitlement',obj({'code':S},['code']))
route('/v1/link/start','post','Link');route('/v1/link/{code}','get','Link')
route('/v1/link/{code}/complete','post','Link',obj({'user_id':S},['user_id']),description='Administrator-only local linking; source=admin, not Zalo OAuth')
for method in ['get','post']:
 route('/v1/auth/zalo/start',method,'ZaloStartResponse','ZaloStartRequest' if method=='post' else None,public=True,description='Start registered TN User OAuth v4 with a fresh PKCE verifier and 10-minute state. An existing registered device requires its owner Bearer session; fresh devices can start anonymously. Configuration must supply TN app_id, app secret environment reference and registered HTTPS redirect_uri. No upstream Original app identity or Premium entitlement is reused.')
 operation=paths['/v1/auth/zalo/start'][method]
 operation['security']=[{}, {'bearerAuth':[]}]
 for status,description in [('409','Device already registered or ownership changed'),('429','Pending sign-in limit reached')]:operation['responses'][status]={'description':description,'content':{'application/json':{'schema':ref('ErrorBody')}}}
 if method=='get':operation['parameters']=[{'name':key,'in':'query','required':True,'schema':value} for key,value in schemas['ZaloStartRequest']['properties'].items()]
route('/v1/auth/zalo/continue','get',S,public=True,description='Same-origin, no-store QR landing page. Shows the short confirmation code and links only to the official Zalo OAuth authorization URL.')
paths['/v1/auth/zalo/continue']['get']['responses']['200']={'description':'Pairing confirmation page','content':{'text/html':{'schema':S}}}
paths['/v1/auth/zalo/continue']['get']['responses']['410']={'description':'Pairing expired','content':{'text/html':{'schema':S}}}
paths['/v1/auth/zalo/continue']['get']['parameters']=[{'name':'state','in':'query','required':True,'schema':{'type':'string','minLength':43,'maxLength':43}}]
route('/v1/auth/zalo/status','post','ZaloStatusResponse','ZaloStatusRequest',public=True,description='Poll a QR sign-in using its private client proof and device ID; returns only pending, authorized, denied or expired. Never returns the OAuth code or TN session.')
paths['/v1/auth/zalo/status']['post']['responses']['409']={'description':'State, proof, device or configuration changed','content':{'application/json':{'schema':ref('ErrorBody')}}}
route('/v1/auth/zalo/callback','get',S,public=True,description='Registered HTTPS browser callback. Validates state and stores its one-time authorization code, but never issues a TN session or exposes the code in the response. The initiating client must still complete using its private client_proof.')
callback=paths['/v1/auth/zalo/callback']['get']
callback['parameters']=[
 {'name':'state','in':'query','required':True,'schema':{'type':'string','minLength':1}},
 {'name':'code','in':'query','required':False,'schema':{'type':'string','minLength':1,'maxLength':4096}},
 {'name':'error','in':'query','required':False,'schema':S},
 {'name':'error_reason','in':'query','required':False,'schema':S},
]
callback['responses']['200']={'description':'Return to TN Assistant to complete sign-in','content':{'text/html':{'schema':S}}}
callback['responses']['409']={'description':'State expired, already used, configuration changed or callback code conflicts','content':{'application/json':{'schema':ref('ErrorBody')}}}
route('/v1/auth/zalo/complete','post','AuthSession','ZaloCompleteRequest',public=True,description='Consume the state once using the initiating client proof and exact device ID. Exchanges code+PKCE at official Zalo OAuth v4, verifies /me identity, then commits an ordinary TN session transaction. Existing source session must remain active before and after exchange. Device ownership and account limit are rechecked. A new guest identity upgrades in place; an already known app-scoped Zalo identity retains its existing account. No automatic Premium grant. Provider/transport failure consumes the attempt: start sign-in again, never replay the authorization code.')
for status,description in [('409','State/proof/device/source-session/ownership conflict or account device limit'),('502','Zalo token/profile service unavailable or response invalid')]:paths['/v1/auth/zalo/complete']['post']['responses'][status]={'description':description,'content':{'application/json':{'schema':ref('ErrorBody')}}}
route('/v1/payments','get','OrderList');route('/v1/payments','post','Order',obj({'product_id':S},['product_id']),status='201')
route('/sandbox/checkout/{id}','get',S,public=True,description='Public sandbox checkout page for the referenced order. Returns text/html; charset=utf-8. Order lookup failure returns 404; non-GET methods return 405.')
paths['/sandbox/checkout/{id}']['get']['responses']['200']={'description':'Sandbox checkout page','content':{'text/html; charset=utf-8':{'schema':S}}}
paths['/sandbox/checkout/{id}']['get']['responses']['404']={'description':'Order not found','content':{'application/json':{'schema':ref('ErrorBody')}}}
paths['/sandbox/checkout/{id}']['get']['responses']['405']={'description':'Only GET is supported'}
for status in ['400','401','403','503']:
 paths['/sandbox/checkout/{id}']['get']['responses'].pop(status,None)
for download_method in ['get','head']:
 delegated_download('/downloads/{name}',download_method,'Public delegated file download for one validated path segment. net/http.ServeFile determines the response; no fixed media, cache, range, or filename schema is asserted.')
route('/v1/payments/{id}','get','Order');route('/v1/payments/{id}/sandbox','post','Order',obj({'status':{'type':'string','enum':['paid','failed','cancelled']}},['status']))
route('/v1/payments/webhook','post','Order',obj({'event_id':S,'order_id':S,'status':S},['event_id','order_id','status']),public=True,description='HMAC SHA256 of exact raw body via X-TN-Signature; TN_WEBHOOK_SECRET. Event id and paid fulfillment idempotent.')
route('/v1/history','get','HistoryEntryList');route('/v1/history','post','HistoryEntry',obj({'kind':S,'text':S,'result':O},['kind','text']),status='201')
traffic_check_request=obj({'plate':{'type':'string','minLength':3,'maxLength':24,'pattern':'^[A-Za-z0-9 .-]{3,24}$'}},['plate']); traffic_check_request['additionalProperties']=False
route('/v1/content','get','ContentList');route('/v1/traffic/check','post',{'oneOf':[ref('TrafficCheckResponse'),ref('TrafficStatusResponse')]},traffic_check_request,description='Authenticated traffic lookup. Legacy provider violations/data arrays are projected to documented violation rows; provider metadata is never returned.',extra_responses={'502':'Provider response is not a documented traffic shape'})
route('/v1/weather/current','get',O,description='Authenticated MET Norway Locationforecast proxy. Coordinates are truncated to four decimals, responses are cached according to upstream expiry and identify MET Norway attribution; the client never calls MET Norway directly.',extra_responses={'502':'Weather provider returned invalid or unusable forecast data'})
paths['/v1/weather/current']['get']['parameters']=[{'name':'lat','in':'query','required':True,'schema':{'type':'number','minimum':-90,'maximum':90}},{'name':'lon','in':'query','required':True,'schema':{'type':'number','minimum':-180,'maximum':180}}]
route('/v1/diagnostics','get','DiagnosticList');route('/v1/diagnostics','post','Diagnostic',obj({'kind':S,'message':S,'details':O},['kind','message']),status='201')
route('/v1/releases/latest','get','Release',public=True,description='Public read-only endpoint. Returns the newest published release for application_id. Supported IDs: vn.tn.assistant and vn.tn.assistant.preview. Unpublished drafts are never returned. If omitted, returns only legacy catalog entries without an application_id; channel-specific releases are never mixed.')
paths['/v1/releases/latest']['get']['responses'].pop('401',None)
paths['/v1/releases/latest']['get']['responses'].pop('403',None)
paths['/v1/releases/latest']['get']['parameters']=[{'name':'application_id','in':'query','required':False,'schema':{'type':'string','enum':['vn.tn.assistant','vn.tn.assistant.preview']}}]
route('/v1/assistant/text','post','AssistantResponse','AssistantRequest',description='Premium AI fallback after commands; tools mode opt-in. Validated tools: open app, navigate, call, search/play through the configured media app, set an Android alarm, and create a calendar reminder. Calls, alarms, and reminders require a single-use confirmation_token. Live weather/news/market/lottery/TV facts require a configured live provider; otherwise the assistant must state that current data is unavailable. Client reuses request_id on retry and MUST skip directives when replayed=true. Context uses authenticated account/device, 12 messages, 30 min TTL. Processing budget 45 seconds.');route('/v1/tts','post','TTSResult',obj({'text':S,'speaker_id':S},['text']))
call_api_response=obj({'request_id':ai_request_identifier,'action_id':legacy_action_identifier,'result':{'type':'string','enum':['success','fail']},'status':{'type':'string','enum':['dispatched','completed']},'wait_result':B,'upstream_confirmed':B,'replayed':B,'reason':S},['request_id','action_id','result','status','wait_result','upstream_confirmed','replayed'])
call_api_request=obj({'request_id':ai_request_identifier,'action_id':legacy_action_identifier},['request_id','action_id']); call_api_request['additionalProperties']=False
route('/v1/assistant/call-api','post',call_api_response,call_api_request,description='Authenticated callback dispatch acknowledgment for a completed same-account/device action. Independent runtime retires legacy callbacks with 410; provider completion is not returned. When wait_result=true, provider failures remain HTTP 200 result=fail objects.',extra_responses={'404':'Action or request not found','409':'Callback replay, provenance conflict, in-progress, or terminal callback failure','410':'Legacy callback retired','502':'Invalid retained CallApi action or callback payload'})
receipt_id={'type':'string','minLength':1,'maxLength':128,'pattern':'^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$'}
device_event_response=obj({'accepted':B,'replayed':B,'generation':I,'event_id':receipt_id},['accepted','replayed','generation','event_id'])
device_action_response=obj({'accepted':B,'replayed':B,'generation':I,'request_id':receipt_id,'action_id':receipt_id},['accepted','replayed','generation','request_id','action_id'])
route('/v1/device/events','post',device_event_response,'DeviceEventRequest',description='Independent-runtime private-mode device event receipt. Requires a bearer session bound to the owned device; ownership, revocation, replay, conflict, and generation checks are enforced.',extra_responses={'409':'Replay, conflict, or generation mismatch'},security=[{'bearerAuth':[]}])
paths['/v1/device/events']['post']['responses'].pop('503',None)
route('/v1/device/actions/results','post',device_action_response,'DeviceActionResultRequest',description='Independent-runtime private-mode action result receipt. Requires a bearer session bound to the owned device; ownership, revocation, replay, conflict, and generation checks are enforced.',extra_responses={'404':'Action or device session not found','409':'Replay, conflict, or generation mismatch'},security=[{'bearerAuth':[]}])
paths['/v1/device/actions/results']['post']['responses'].pop('503',None)
route('/v1/releases/repair/{code}','get','Release',public=False,description='Authenticated release repair lookup. The runtime accepts a four-character alphanumeric code and returns only its assigned published release; malformed descendants are not exhaustively specified.',extra_responses={'404':'Invalid, missing, or unassigned repair code','409':'Ambiguous published repair code'})
route('/v1/assistant/location','post','AssistantLocationResponse','AssistantLocationRequest',description='Resolve only an original MapDirection action from a completed assistant request belonging to the authenticated user and device. The client cannot supply URL or callback payload. Callback stays on the bound NLU origin, uses original common signing and cached replay; actions expire after 30 minutes. Private callback content is volatile for 5 minutes and never persisted. status=speech (original code1) does not authorize navigation.',extra_responses={'409':'Callback conflict, in-progress, terminal failure, or unavailable/rejected endpoint','410':'Legacy callback retired','502':'Provider transport, application, or invalid callback response'})
paths['/v1/tts']['post']['description']='Authenticated synthesis. In independent runtime with TN_TTS_PROVIDER=original, use the authenticated account saved agent_voice: south maps to speaker 5, north to speaker 11. Missing or invalid saved choice retains the configured provider speaker. Request speaker_id and agent_voice fields do not override this selection. Other TTS providers retain their existing voice configuration. Audio remains on the authenticated TN origin.'
paths['/v1/auth/login']['post']['description']='Username/password login. Omit device binding, or provide both device_id (8..128 characters) and device_name (1..240 characters); a device_name without device_id is ignored.'
route('/v1/assistant/traffic-violations','post','AssistantTrafficUploadResponse','AssistantTrafficUploadRequest',description='Upload observed five-field violations only for a completed, non-cached-only CheckTrafficViolation action of the authenticated account/device. Registration number comes solely from the stored original action; target path is fixed to Original update-traffic-violations under bound NLU origin. Same request/action data replays cached acknowledgment; changed rows conflict. Submitted/transport_ack means Original HTTP2xx acknowledgment, not independently verified upstream cache storage. Private content remains volatile only.',extra_responses={'409':'Traffic query disabled or callback conflict, in-progress, or terminal failure','502':'Provider transport, application, or traffic upload rejection'})
binary_route('/v1/tts/audio/{id}','get','Authenticated owner-only TTS audio. Expired records return 410; foreign ownership returns 403. Responses are private/no-store with Accept-Ranges; one satisfiable range returns 206 and a syntactically valid unsatisfiable range returns 416.',('audio/wav','audio/mpeg'),{'410':'Audio expired or unavailable'})
binary_route('/v1/tts/audio/{id}','head','HEAD metadata for authenticated owner-only TTS audio; repeats applicable status and headers with an empty body.',('audio/wav','audio/mpeg'),{'410':'Audio expired or unavailable'})
schemas['WakeWordResponse']=obj({'detected':B,'score':{'type':'number','minimum':0,'maximum':1},'wake_word':{'type':'string','maxLength':256},'request_id':{'type':'string','maxLength':256},'provider_latency_ms':{'type':'integer','minimum':0,'maximum':600000}},['detected']); schemas['WakeWordResponse']['additionalProperties']=False
for path,result in [('/v1/speech/decode','SpeechResult'),('/v1/speech/wake-word/detect','WakeWordResponse')]:
	 extra = {'413':'Audio body is empty or exceeds 2 MiB','502':'Wake-word provider unavailable or returned an invalid response'} if path.endswith('/wake-word/detect') else {'413':'Audio body is empty or exceeds the decoder limit','415':'Unsupported audio media type','422':'No speech was recognized','502':'Speech provider unavailable or returned an invalid response'}
	 route(path,'post',result,extra_responses=extra);paths[path]['post']['requestBody']={'required':True,'content':{mime:{'schema':{'type':'string','format':'binary'}} for mime in ['audio/wav','audio/pcm','application/octet-stream']}}

paths['/v1/speech/decode']['post']['description']='Authenticated POST speech decoding. Independent runtime accepts audio/wav, audio/pcm, and application/octet-stream with optional sample_rate=16000 and channels=1; successful responses guarantee non-empty text and request_id, source is deepgram or tn_asr, and provider_latency_ms is conditional. Legacy runtime uses the same media types, normalizes provider output to text, request_id, and gateway-measured provider_latency_ms, and does not add source or language.'
paths['/v1/speech/wake-word/detect']['post']['description']='Authenticated POST wake-word detection. Independent runtime currently returns WAKE_DETECTION_NOT_READY (503) before reading the body. Legacy runtime forwards the exact Content-Type and bytes to the configured wake_word provider without media-type validation, so arbitrary or missing Content-Type values are accepted; the provider JSON is projected to detected plus bounded documented optional fields.'
paths['/v1/speech/wake-word/detect']['post']['requestBody']['content']['*/*']={'schema':{'type':'string','format':'binary'}}
route('/v1/speech/stream','get','SpeechEvent',description='WebSocket upgrade. Bearer header. Start SpeechStart JSON, PCM16 binary packets, end/cancel JSON. Events SpeechEvent. Missing WSS with configured HTTP ASR: STREAMING_UNSUPPORTED; missing all ASR: PROVIDER_NOT_CONFIGURED.')
route('/v1/admin/runtime/config','get',O,description='Administrator-only bounded runtime configuration; sensitive provider and AI secrets are redacted or write-only.',extra_responses={'405':'Only GET and PUT are supported'},security=[{'bearerAuth':[]}])
route('/v1/admin/runtime/config','put',O,O,description='Administrator-only runtime configuration update. Sensitive provider and AI secrets are write-only; unsupported fields are not implied.')
route('/v1/admin/operations','get',O,description='Administrator-only bounded operational records; sensitive fields are redacted and responses are no-store.')
route('/v1/admin/settings/auth','get','AuthSettingsResponse',description='Administrator-only view of the backend-controlled authentication configuration: per-method registration/login switches, the TN-account login identifier, email policy settings, email delivery readiness (honest not_configured when no provider is configured), and the current revision for optimistic concurrency.',security=[{'bearerAuth':[]}])
route('/v1/admin/settings/auth','put','AuthSettingsResponse','AuthSettingsUpdate',description='Administrator-only authentication configuration update. The body requires exactly revision and config; a stale revision returns CONFIG_CONFLICT at 409. An invalid configuration returns INVALID_AUTH_CONFIG at 400 and nothing is persisted. Changes are audit-logged as auth.config.update and persist across restarts. Enabling google login requires enabling google registration.',extra_responses={'400':'INVALID_AUTH_CONFIG','403':'Administrator bearer required','409':'CONFIG_CONFLICT'},security=[{'bearerAuth':[]}])
schemas['AuthSettingsUpdate']=obj({'revision':{'type':'integer','minimum':1},'config':{'type':'object','additionalProperties':True,'description':'The complete desired configuration; mergeable partial updates are accepted.'}},['revision','config'])
schemas['AuthSettingsResponse']=obj({'revision':{'type':'integer'},'config':ref('AuthMethods'),'email_delivery':{'type':'object','description':'Honest delivery readiness: configured=false,state=not_configured when no email provider is set up.'}},['config'])
admin_models=[('users','User'),('devices','Device'),('products','Product'),('content','Content'),('releases','Release')]
for kind,model in admin_models:
 description='Administrator-only resource management; bearer authentication with administrator authorization is required.'
 req=O if kind=='users' else ref(model)
 route('/v1/admin/'+kind,'get',model+'List',description=description)
 route('/v1/admin/'+kind,'post',model,req,description=description)
 route('/v1/admin/'+kind,'put',model,O,description=description)
 if kind not in ('users','devices'):
  route('/v1/admin/'+kind,'delete',O,description=description)
 for method,result,request in [('get',model,None),('post',model,req),('put',model,O),('delete',O,None)]:
  route('/v1/admin/'+kind+'/{id}',method,result,request,description=description)
req=obj({'product_id':S,'count':I,'uses':I,'expires_at':S},['product_id'])
route('/v1/admin/activation-codes','get','ActivationCodeList',description='Administrator-only activation-code listing; bearer authentication with administrator authorization is required.')
route('/v1/admin/activation-codes','post','ActivationCodeList',req,status='201',description='Administrator-only activation-code creation; bearer authentication with administrator authorization is required.')
route('/v1/admin/activation-codes/{id}','get','ActivationCode',description='Administrator-only activation-code lookup by code; bearer authentication with administrator authorization is required.')
route('/v1/admin/activation-codes/{id}','post','ActivationCodeList',req,status='201',description='Administrator-only activation-code creation alias; bearer authentication with administrator authorization is required.')
route('/v1/admin/activation-codes/{id}','put','ActivationCodeUpdate',O,description='Administrator-only activation-code update; bearer authentication with administrator authorization is required.')
route('/v1/admin/activation-codes/{id}','delete',description='Administrator-only activation-code deletion; bearer authentication with administrator authorization is required.')
route('/v1/admin/users/{id}/reset-password','post',O,obj({'password':{'type':'string','minLength':10,'maxLength':72,'description':'At least 10 Unicode characters and at most 72 UTF-8 bytes.'}},['password']),description='Administrator-only password reset. POST-only; password is write-only and no secret is returned.',extra_responses={'405':'Only POST is supported'})
route('/v1/admin/link/{code}/complete','post','Link',obj({'user_id':S},['user_id']),description='Administrator-only link completion alias; preserves prefix dispatch and source-established ownership checks.')
for kind,model in [('payments','Order'),('diagnostics','Diagnostic'),('history','HistoryEntry')]:route('/v1/admin/'+kind,'get',model+'List')
route('/v1/admin/overview','get',O)
route('/v1/admin/premium-local/{id}','get','LocalPremium',description='Administrator only. Account-scoped local Premium status; upstream_granted is always false.')
route('/v1/admin/premium-local/{id}','put','LocalPremium',obj({'duration_days':{'type':'integer','minimum':1,'maximum':365}},['duration_days']),description='Administrator only. Grant or replace local Premium expiry, without payment. Audited; does not grant upstream provider rights.')
route('/v1/admin/premium-local/{id}','delete','LocalPremium',description='Administrator only. Revoke local rights only, preserving other entitlements and audit history.')
for kind,model in [('config',O),('providers','Providers')]:route('/v1/admin/'+kind,'get',model);route('/v1/admin/'+kind,'put',model,model)
route('/v1/admin/ai/providers','get','AIProviders',description='Administrator only. Keys are write-only; encrypted ciphertext is never returned.')
route('/v1/admin/ai/providers','put','AIProviders','AIProviders',description='Administrator only. Replace ordered providers; AES-GCM keys use a private master-key file outside SQLite.')
route('/v1/admin/ai/providers/test','post',O,obj({'id':S},['id']),description='Administrator only. Counts against provider quota; no provider response text or credentials returned.')
# Owner-managed roads and licensed news; no invented coverage or scraped content.
managed_road=obj({'id':S,'kind':{'type':'string','enum':['road','camera','sign']},'latitude':{'type':'number'},'longitude':{'type':'number'},'bearing':{'type':'number','minimum':0,'exclusiveMaximum':True,'maximum':360},'max_speed':{'type':'number','minimum':1,'maximum':200,'nullable':True},'name':S,'type':S,'road_group':{'type':'string','maxLength':160},'start_latitude':{'type':'number','minimum':-90,'maximum':90},'start_longitude':{'type':'number','minimum':-180,'maximum':180},'end_latitude':{'type':'number','minimum':-90,'maximum':90},'end_longitude':{'type':'number','minimum':-180,'maximum':180},'source':S,'license':S,'source_updated_at':{'type':'string','format':'date-time'}},['kind','latitude','longitude','bearing','source','license','source_updated_at'])
managed_news=obj({'id':S,'title':S,'text':S,'source':S,'license':S,'source_updated_at':{'type':'string','format':'date-time'},'rights_confirmed':B,'published':B},['title','text','source','license','source_updated_at','rights_confirmed'])
schemas['ManagedRoad']=managed_road;schemas['ManagedNews']=managed_news
schemas['NewsSource']=obj({'id':S,'name':S,'url':S,'region':S,'category':S,'language':{'type':'string','enum':['vi','en','multi']}},['id','name','url','region','category','language'])
schemas['SavedAddress']=obj({'id':S,'name':S,'address':S,'lat':{'type':'number','minimum':-90,'maximum':90},'lon':{'type':'number','minimum':-180,'maximum':180},'created_at':{'type':'string','format':'date-time'},'updated_at':{'type':'string','format':'date-time'}},['id','name','address','created_at','updated_at'])
managed_config=obj({'driving_enabled':B,'local_tts_url':S,'tts_voice':S})
route('/v1/admin/managed/config','get',managed_config);route('/v1/admin/managed/config','put',managed_config,managed_config)
route('/v1/admin/managed/roads','get',obj({'items':arr(ref('ManagedRoad'))}));route('/v1/admin/managed/roads','post',O,'ManagedRoad')
route('/v1/admin/managed/roads/{id}','put',O,'ManagedRoad');route('/v1/admin/managed/roads/{id}','delete')
route('/v1/admin/managed/roads/import','post',O,obj({'items':arr(ref('ManagedRoad'))},['items']),description='Administrator only. 1..2000 records per batch; source, ODbL attribution/license and source date required.')
route('/v1/admin/managed/roads/import-kiki','post',O,obj({'area':{'type':'string','enum':['speedlimit','speedcam']},'payload':O,'source_updated_at':{'type':'string','format':'date-time'}},[]),description='Administrator only. Imports one operator-supplied original-app driving gateway payload ({code:0,data:[...]}, 1..2000 rows) into managed roads. Unknown speeds are preserved as unknown; non-zero gateway codes are refused, never coerced. Import never enables driving; enablement stays the runtime-config authority gate (CAP-003).')
route('/v1/admin/managed/feedback','get',O)
route('/v1/admin/managed/feedback','post',O,obj({'message':{'type':'string','minLength':1,'maxLength':4000},'road_id':S},['message']),status='201',description='Administrator-only managed-feedback alias. Returns a pending feedback record. This contract does not claim general create, upsert, or conflict semantics.')
route('/v1/admin/managed/feedback/{id}','patch',O,obj({'status':{'type':'string','enum':['accepted','rejected']},'review_note':S},['status']))
route('/v1/driving/feedback','post',O,obj({'road_id':S,'message':S},['message']))
route('/v1/admin/managed/news','get',obj({'items':arr(ref('ManagedNews'))}));route('/v1/admin/managed/news','post',O,'ManagedNews')
route('/v1/admin/managed/news/{id}','get',O);route('/v1/admin/managed/news/{id}','put',O,'ManagedNews');route('/v1/admin/managed/news/{id}','delete')
route('/v1/admin/managed/news/{id}/audio','post',O,status='202',description='Administrator only. Queue local TTS generation of owned/licensed content.')
route('/v1/admin/managed/news/{id}/job','get',O,description='Administrator only. queued/running/ready/failed with completed_chunks, total_chunks, error_code.')
route('/v1/news/managed','get',O,description='Premium only. Published owner-managed licensed news.')
route('/v1/news/sources','get',obj({'items':arr(ref('NewsSource')),'count':I,'content_policy':S}),description='Premium only. Curated publisher homepage directory (47 sources); returns attribution and external links, not article text or audio. Third-party article text/audio requires separate rights confirmation.')
schemas['ManagedNewsPlayRequest']=obj({'client_capabilities':{'type':'object','additionalProperties':{'type':'boolean'},'description':'The client must advertise player_podcast=true before the server emits a PlayerPodcast directive.'}},['client_capabilities'])
route('/v1/news/managed/{id}/play','post',O,'ManagedNewsPlayRequest',description='Premium only. Returns PlayerPodcast directive only to clients advertising player_podcast=true; audio endpoint requires the same bearer authentication.')
for audio_method in ['get','head']:
 managed_news_binary('/v1/news/managed/{id}/audio',audio_method,'Premium-only published managed-news audio; Content-Type is the generated audio MIME and Cache-Control is private, no-store. Range handling is delegated to net/http.ServeContent; HEAD returns headers and an empty body.',{'404':'Malformed or unavailable managed-news item','410':'Generated audio file is missing','500':'Generated audio is invalid','405':'Only GET and HEAD are supported','409':'Audio is not ready'})
route('/v1/addresses','get',obj({'items':arr(ref('SavedAddress'))}),description='Authenticated account-scoped saved destinations. GET and DELETE remain available after Premium expiry so users can access or remove their own data.')
route('/v1/addresses','post',obj({'item':ref('SavedAddress')}),'SavedAddressInput',description='Premium address_book entitlement required. Creates or updates by normalized destination name; maximum 20 entries per account.')
route('/v1/addresses/{id}','put',obj({'item':ref('SavedAddress')}),'SavedAddressInput',description='Premium address_book entitlement required. Updates only the authenticated owner entry.')
route('/v1/addresses/{id}','delete',O,description='Deletes only the authenticated owner entry; remains available after Premium expiry.')
schemas['SavedAddressInput']=obj({'name':{'type':'string','minLength':1,'maxLength':40},'address':{'type':'string','minLength':3,'maxLength':500},'lat':{'type':'number','minimum':-90,'maximum':90},'lon':{'type':'number','minimum':-180,'maximum':180}},['name','address'])
route('/v1/admin/link/{code}/complete','post','Link',obj({'user_id':S},['user_id']))
spec={'openapi':'3.0.3','info':{'title':'TN Assistant backend','version':'1.0.0','description':'Local backend, sandbox payments; real provider credentials required, no simulated cloud recognition.'},'servers':[{'url':'http://127.0.0.1:8080'}],'security':[{'bearerAuth':[]}],'paths':paths,'components':{'securitySchemes':{'bearerAuth':{'type':'http','scheme':'bearer'}},'schemas':schemas}}
parser=argparse.ArgumentParser(description='Generate the TN Assistant OpenAPI artifact')
parser.add_argument('--output',type=Path,help='Output JSON path (defaults to the repository api/openapi.json)')
args=parser.parse_args()
target=(args.output.expanduser().resolve() if args.output else Path(__file__).resolve().parent.parent/'api'/'openapi.json')
target.parent.mkdir(parents=True,exist_ok=True);target.write_text(json.dumps(spec,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
print('OpenAPI: '+str(len(paths))+' paths, '+str(len(schemas))+' schemas')

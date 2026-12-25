# Changelog

## [0.3.1](https://github.com/hieplam/horus/compare/v0.3.0...v0.3.1) (2026-12-25)


### Features

* **music:** run generate_music through the job queue in the stack ([#383](https://github.com/hieplam/horus/issues/383)) ([14f2260](https://github.com/hieplam/horus/commit/14f2260e15a72d712407b5132aef56ef8eda2166))

## [0.3.0](https://github.com/hieplam/horus/compare/v0.2.2...v0.3.0) (2026-12-25)


### ⚠ BREAKING CHANGES

* **mcp:** refuse an argument that a tool does not have, in the envelope ([#380](https://github.com/hieplam/horus/issues/380))

### Features

* **music:** add generate_music with two music workflows ([#382](https://github.com/hieplam/horus/issues/382)) ([443e3e6](https://github.com/hieplam/horus/commit/443e3e6775aea4ea5296c5af0f728a7908cc351d))
* **workflows:** it-illustration draws with euler and 6 steps ([#376](https://github.com/hieplam/horus/issues/376)) ([9c06e79](https://github.com/hieplam/horus/commit/9c06e79460173acb17176d332c8e3ed8a5ac28b3))


### Bug Fixes

* **comfy:** a ComfyUI that answers with an HTTP error is BACKEND_UNAVAILABLE ([#370](https://github.com/hieplam/horus/issues/370)) ([#371](https://github.com/hieplam/horus/issues/371)) ([11ada9a](https://github.com/hieplam/horus/commit/11ada9a801934c85885f26cfcffff83bfa783ec0))
* **mcp:** refuse an argument that a tool does not have, in the envelope ([#380](https://github.com/hieplam/horus/issues/380)) ([2eb784f](https://github.com/hieplam/horus/commit/2eb784fc1ceb2ecdf177fe37bf7301cd8bbb2bb9))

## [0.2.2](https://github.com/hieplam/horus/compare/v0.2.1...v0.2.2) (2026-12-23)


### Features

* **backend:** set up and run horus on Linux ([#354](https://github.com/hieplam/horus/issues/354)) ([7b41923](https://github.com/hieplam/horus/commit/7b41923a9c4ddba671c13240e930f5daafcfc8b6))
* **mcp:** edit_image in the stack: the upload route and the job id ([#365](https://github.com/hieplam/horus/issues/365)) ([#368](https://github.com/hieplam/horus/issues/368)) ([84fdae7](https://github.com/hieplam/horus/commit/84fdae7f947e33dfe41e6f5413624b11824992aa))
* **mcp:** edit_image keeps text right: regions and the check of the text ([#365](https://github.com/hieplam/horus/issues/365)) ([#369](https://github.com/hieplam/horus/issues/369)) ([57a9b3d](https://github.com/hieplam/horus/commit/57a9b3d84a51222ea9d6ddb9a35110ed96e2c3d9))
* **mcp:** edit_image, edit an image by instruction on the direct path ([#365](https://github.com/hieplam/horus/issues/365)) ([#367](https://github.com/hieplam/horus/issues/367)) ([99a594c](https://github.com/hieplam/horus/commit/99a594c1166372134314799b7ac606adf8e1fe6c))


### Bug Fixes

* **speak:** a word with aligned false starts and ends in sound ([#350](https://github.com/hieplam/horus/issues/350)) ([#364](https://github.com/hieplam/horus/issues/364)) ([ebd5ef5](https://github.com/hieplam/horus/commit/ebd5ef53941814f6360576d4338578b0da09f00f))

## [0.2.1](https://github.com/hieplam/horus/compare/v0.2.0...v0.2.1) (2026-12-09)


### Bug Fixes

* **speech:** use vieneu 3.8.7 in the speech venv and the worker image ([#351](https://github.com/hieplam/horus/issues/351)) ([9b387db](https://github.com/hieplam/horus/commit/9b387db189b2101ae5a354f3ebbc18dd29213150))

## [0.2.0](https://github.com/hieplam/horus/compare/v0.1.10...v0.2.0) (2026-12-09)


### ⚠ BREAKING CHANGES

* **mcp:** the caller gives no file path, and downloads the file (ADR 0054) ([#344](https://github.com/hieplam/horus/issues/344))

### Features

* **cli:** commands that give a script the result of the MCP tools (ADR 0056) ([#346](https://github.com/hieplam/horus/issues/346)) ([85f7fe0](https://github.com/hieplam/horus/commit/85f7fe02d50b9947c6c4e7842677181e03497df0))
* **mcp:** a session starts when a dependency is down (ADR 0053) ([#343](https://github.com/hieplam/horus/issues/343)) ([8b769e0](https://github.com/hieplam/horus/commit/8b769e0d89e3e2ec73bf7335dbe78e957eafc307))
* **mcp:** describe_workflow gives the details of each voice (voice_details) ([#349](https://github.com/hieplam/horus/issues/349)) ([f1b7280](https://github.com/hieplam/horus/commit/f1b728047010e627e125341368267b93ad432679))
* **mcp:** generate_speech returns the time of each word of the text (ADR 0055) ([#347](https://github.com/hieplam/horus/issues/347)) ([9d4b62d](https://github.com/hieplam/horus/commit/9d4b62de98cfd0a95923d6f6bfede4f7837693b0))
* **mcpserver:** generate_speech in the stack submits a speech job to jobs.speech ([#310](https://github.com/hieplam/horus/issues/310)) ([#321](https://github.com/hieplam/horus/issues/321)) ([05ffc8c](https://github.com/hieplam/horus/commit/05ffc8cac5949b8575979ae4d8e73b0d03ae2da6))
* **mcpserver:** install_workflow, uninstall_workflow and list_workflows of a speech workflow in the stack ([#311](https://github.com/hieplam/horus/issues/311)) ([#320](https://github.com/hieplam/horus/issues/320)) ([c0f0439](https://github.com/hieplam/horus/commit/c0f04394d6081eafbc1cc19aebdb868304224b56))
* **mcpserver:** the download route gives the audio file of a speech job, and download_url in the speech result ([#312](https://github.com/hieplam/horus/issues/312)) ([#324](https://github.com/hieplam/horus/issues/324)) ([b776bb6](https://github.com/hieplam/horus/commit/b776bb6fb2d2b0c093225402f2a2ca027a954a37))
* **mcp:** the caller gives no file path, and downloads the file (ADR 0054) ([#344](https://github.com/hieplam/horus/issues/344)) ([5a80ff2](https://github.com/hieplam/horus/commit/5a80ff23e43db39a8102b59871e52e57b13678aa))
* **speak:** generate_speech returns wrong_word_share (ADR 0050) ([#334](https://github.com/hieplam/horus/issues/334)) ([6375280](https://github.com/hieplam/horus/commit/6375280e2a39b826447895cabf65e6d42b0c409d))
* **stack:** add the worker image and mount the speech models of the host ([#308](https://github.com/hieplam/horus/issues/308)) ([#319](https://github.com/hieplam/horus/issues/319)) ([b6afb1a](https://github.com/hieplam/horus/commit/b6afb1a4fea4c9dba79c261d7f744ae8a4b4fe0a))
* **webui:** show speech jobs and the two counts of slots ([#313](https://github.com/hieplam/horus/issues/313)) ([#325](https://github.com/hieplam/horus/issues/325)) ([2dddd90](https://github.com/hieplam/horus/commit/2dddd90b77134ba3aa7968aec31c906a72a1bf4d))
* **worker:** speech jobs run in their own slots (HORUS_SPEECH_CONCURRENCY) ([#309](https://github.com/hieplam/horus/issues/309)) ([#317](https://github.com/hieplam/horus/issues/317)) ([e8fd094](https://github.com/hieplam/horus/commit/e8fd09457e4afd7c248cefea8455a0d913b57119))


### Bug Fixes

* **cli:** order the uninstall lines, name horus setup in the workflow list, state the 0.x bump rule ([#166](https://github.com/hieplam/horus/issues/166)) ([#304](https://github.com/hieplam/horus/issues/304)) ([bec8a44](https://github.com/hieplam/horus/commit/bec8a44f6d029215134354e00c7dcc16b4eb5c8c))
* **doctor:** say there is no repo outside a clone, and warn when the install folder and the repo overlap ([#303](https://github.com/hieplam/horus/issues/303)) ([ea7556f](https://github.com/hieplam/horus/commit/ea7556f0383cb9a6e5d891debf5a45ae7c0a11a8))
* **herr:** next_step texts need no horus repo ([#167](https://github.com/hieplam/horus/issues/167)) ([#300](https://github.com/hieplam/horus/issues/300)) ([e989379](https://github.com/hieplam/horus/commit/e989379d766d624bb43efbbac07abc94fa8644c1))
* **jobs:** the readiness and the worker log name the image slots and the speech slots ([#326](https://github.com/hieplam/horus/issues/326)) ([#329](https://github.com/hieplam/horus/issues/329)) ([1fa660c](https://github.com/hieplam/horus/commit/1fa660cf16a7d8a9af685608eb44c4b9fb8f5d8b))
* **mcpserver:** log a client cancel as INFO, not crashed ([#316](https://github.com/hieplam/horus/issues/316)) ([#318](https://github.com/hieplam/horus/issues/318)) ([2ee3834](https://github.com/hieplam/horus/commit/2ee38340d66b2744ea32478a99203d8ac196f418))
* **mcpserver:** name the folder of a 2026-07-28 client, and document the stack update ([#267](https://github.com/hieplam/horus/issues/267)) ([#306](https://github.com/hieplam/horus/issues/306)) ([e1788c5](https://github.com/hieplam/horus/commit/e1788c5d0e6d73318bfae066c6ee698839f4515d))
* **mcpserver:** OUTPUT_EXISTS in the stack names the host path ([#323](https://github.com/hieplam/horus/issues/323)) ([#328](https://github.com/hieplam/horus/issues/328)) ([9f16e4c](https://github.com/hieplam/horus/commit/9f16e4c70b688b1469f062da3d4523e9b37e484a))
* **provision:** a NOT SEEN file after a new extra_model_paths.yaml folder asks for a restart ([#129](https://github.com/hieplam/horus/issues/129)) ([#305](https://github.com/hieplam/horus/issues/305)) ([35d7d33](https://github.com/hieplam/horus/commit/35d7d33ec23f86929dd13f3b97fd396ebe551eff))
* **speech:** the speech files of the stack have the loudness -18 LUFS ([#348](https://github.com/hieplam/horus/issues/348)) ([a3cc0a3](https://github.com/hieplam/horus/commit/a3cc0a324e086d760cb14865bd779a241a6b7f58))
* **webui:** short job id is the last 8 characters, and the subject of a running job takes one line ([#272](https://github.com/hieplam/horus/issues/272)) ([#302](https://github.com/hieplam/horus/issues/302)) ([48823e2](https://github.com/hieplam/horus/commit/48823e283502e24848ae6dcff53f828512d1601e))

## [0.1.10](https://github.com/hieplam/horus/compare/v0.1.9...v0.1.10) (2026-12-03)


### Features

* **api:** the download route GET /files/&lt;job id&gt;, and download_url in the result of generate_image ([#291](https://github.com/hieplam/horus/issues/291)) ([1b3bd98](https://github.com/hieplam/horus/commit/1b3bd98df489b990a930857a4446df6b188dbe54))
* **api:** the LAN listener of horus api: HORUS_API_HOSTS, HORUS_API_LAN_BIND and HORUS_API_LAN_PORT ([#290](https://github.com/hieplam/horus/issues/290)) ([f0c2b04](https://github.com/hieplam/horus/commit/f0c2b04df6e73e6a35bc7c17f0020cf314f47273))
* **cli:** horus register -http -url registers horus at a LAN URL ([#289](https://github.com/hieplam/horus/issues/289)) ([253469b](https://github.com/hieplam/horus/commit/253469b14248ff52d8081fb5fbad9b6364efea55))


### Bug Fixes

* **goals:** the home network suite prints no LAN address when the LAN listener does not answer ([#295](https://github.com/hieplam/horus/issues/295)) ([#297](https://github.com/hieplam/horus/issues/297)) ([fc00571](https://github.com/hieplam/horus/commit/fc00571ec4c239818ff8d11aca00d52d10468177))
* **goals:** the home network suite starts ComfyUI from the main checkout, so a worktree works ([#293](https://github.com/hieplam/horus/issues/293)) ([d7281c8](https://github.com/hieplam/horus/commit/d7281c83eb583a0b030ccbf5ab9e76770f9d7dc6))
* **postgres:** TestStubNoSkipLocked accepts a message that comes 2 or more times ([#287](https://github.com/hieplam/horus/issues/287)) ([159a814](https://github.com/hieplam/horus/commit/159a814d3e827e3303bcf16c127464259aa12100))

## [0.1.9](https://github.com/hieplam/horus/compare/v0.1.8...v0.1.9) (2026-11-25)


### Bug Fixes

* **backend:** make comfy-cli 1.25 install and start ComfyUI on macOS ([#275](https://github.com/hieplam/horus/issues/275)) ([8bed310](https://github.com/hieplam/horus/commit/8bed310f68044ec5ad2cd882157e65a3ebc5e5ad))

## [0.1.8](https://github.com/hieplam/horus/compare/v0.1.7...v0.1.8) (2026-11-20)


### Bug Fixes

* **worker:** the panel Running shows the step that ComfyUI reports ([#266](https://github.com/hieplam/horus/issues/266)) ([#270](https://github.com/hieplam/horus/issues/270)) ([3d408b3](https://github.com/hieplam/horus/commit/3d408b3c9087f905bc40db11bbd490b51f7f832c))

## [0.1.7](https://github.com/hieplam/horus/compare/v0.1.6...v0.1.7) (2026-11-20)


### Bug Fixes

* **webui:** the Horus UI shows the host path of a PNG and the times of the viewer ([#264](https://github.com/hieplam/horus/issues/264), [#265](https://github.com/hieplam/horus/issues/265)) ([#268](https://github.com/hieplam/horus/issues/268)) ([b77abeb](https://github.com/hieplam/horus/commit/b77abeb10b7f27d15072328dfa69f2f0af8417ec))

## [0.1.6](https://github.com/hieplam/horus/compare/v0.1.5...v0.1.6) (2026-11-20)


### Bug Fixes

* **stack:** horus-db is healthy only when it accepts TCP ([#257](https://github.com/hieplam/horus/issues/257)) ([#259](https://github.com/hieplam/horus/issues/259)) ([6e83142](https://github.com/hieplam/horus/commit/6e83142f27faf5577ad874e7ee27d742bad5fe0b))

## [0.1.5](https://github.com/hieplam/horus/compare/v0.1.4...v0.1.5) (2026-11-20)


### Bug Fixes

* **stack:** install_workflow plans only model files in HORUS_MODELS_DIR, and list_workflows reads the install state there ([#242](https://github.com/hieplam/horus/issues/242)) ([#249](https://github.com/hieplam/horus/issues/249)) ([35e1e46](https://github.com/hieplam/horus/commit/35e1e46c8f87815ad26d94610be27b0d77dcb45f))

## [0.1.4](https://github.com/hieplam/horus/compare/v0.1.3...v0.1.4) (2026-11-20)


### Features

* **mcpserver:** MCP over HTTP at /mcp with the token, the header checks and register -http ([#204](https://github.com/hieplam/horus/issues/204)) ([#247](https://github.com/hieplam/horus/issues/247)) ([d38888a](https://github.com/hieplam/horus/commit/d38888aa1080033aef55514df946db9a7b3a55ba))

## [0.1.3](https://github.com/hieplam/horus/compare/v0.1.2...v0.1.3) (2026-11-20)


### Features

* **mcpserver:** write caller, resource_key and loaded_resource_key ([#232](https://github.com/hieplam/horus/issues/232)) ([#241](https://github.com/hieplam/horus/issues/241)) ([ede62f4](https://github.com/hieplam/horus/commit/ede62f406c62dbb18911566e347b0b7c7e0b04e5))

## [0.1.2](https://github.com/hieplam/horus/compare/v0.1.1...v0.1.2) (2026-11-20)


### Features

* **catalog:** the kind of a workflow in the manifest and the tools ([#184](https://github.com/hieplam/horus/issues/184)) ([#208](https://github.com/hieplam/horus/issues/208)) ([e190106](https://github.com/hieplam/horus/commit/e190106baf3e002ce110ae8b177d9b030e5c2049))
* **jobs:** the job data, the jobs service and the broker contract suite ([#198](https://github.com/hieplam/horus/issues/198)) ([#213](https://github.com/hieplam/horus/issues/213)) ([193af6b](https://github.com/hieplam/horus/commit/193af6b7fd3c2d62eea888f13195c1b922c94500))
* **mcpserver:** generate_image through the job queue in the stack ([#202](https://github.com/hieplam/horus/issues/202)) ([#240](https://github.com/hieplam/horus/issues/240)) ([58b8d57](https://github.com/hieplam/horus/commit/58b8d57f06b18926141d90380dca35009401d703))
* **postgres:** the job store and the Postgres broker ([#199](https://github.com/hieplam/horus/issues/199)) ([#218](https://github.com/hieplam/horus/issues/218)) ([778401f](https://github.com/hieplam/horus/commit/778401fcc446785c6ef9a598d5ab62ce76e96105))
* **provision:** install a speech workflow: the setup plan, install_workflow, horus setup and horus doctor ([#188](https://github.com/hieplam/horus/issues/188)) ([#221](https://github.com/hieplam/horus/issues/221)) ([87399da](https://github.com/hieplam/horus/commit/87399dac1d92c2f3ee50b4cad54938ae209339a9))
* **provision:** uninstall a speech workflow: uninstall_workflow, horus uninstall and the oracle of speech-install ([#189](https://github.com/hieplam/horus/issues/189)) ([#225](https://github.com/hieplam/horus/issues/225)) ([91abd7a](https://github.com/hieplam/horus/commit/91abd7a35facaf34e7423a13b0362f85f3dab8c0))
* **speak:** the speak service and the tool generate_speech ([#187](https://github.com/hieplam/horus/issues/187)) ([#215](https://github.com/hieplam/horus/issues/215)) ([bf94290](https://github.com/hieplam/horus/commit/bf94290287f347ea0c3e05a0024a73409b0e4b34))
* **speechworker:** the speech worker and its Go adapter ([#186](https://github.com/hieplam/horus/issues/186)) ([#211](https://github.com/hieplam/horus/issues/211)) ([dd15786](https://github.com/hieplam/horus/commit/dd157865a10b16fd5b1225355efd710b5ac01e35))
* **stack:** compose.yaml, horus api, horus ready and NOT_READY ([#201](https://github.com/hieplam/horus/issues/201)) ([#226](https://github.com/hieplam/horus/issues/226)) ([d4a6796](https://github.com/hieplam/horus/commit/d4a6796583b761d807ec1ddde2eb97380a586f4d))
* **webui:** the Horus UI, a read-only page of horus api ([#205](https://github.com/hieplam/horus/issues/205)) ([#234](https://github.com/hieplam/horus/issues/234)) ([99bd780](https://github.com/hieplam/horus/commit/99bd78067adb26254f2c1b64bcc2014e20167de1))
* **worker:** horus worker, the one worker of the job queue ([#200](https://github.com/hieplam/horus/issues/200)) ([#220](https://github.com/hieplam/horus/issues/220)) ([c5a2a47](https://github.com/hieplam/horus/commit/c5a2a47bc062cc4758548c5bc094e0cad19ddb0c))
* **workflows:** add the speech workflow vi-speech ([#185](https://github.com/hieplam/horus/issues/185)) ([#212](https://github.com/hieplam/horus/issues/212)) ([cff691e](https://github.com/hieplam/horus/commit/cff691e674ddf76a30ab53e2391618479446f02b))


### Bug Fixes

* **jobs:** the worker stops a running job at a cancel request ([#219](https://github.com/hieplam/horus/issues/219)) ([#222](https://github.com/hieplam/horus/issues/222)) ([1cb30a4](https://github.com/hieplam/horus/commit/1cb30a4a6f65789e1a078de6614f548a51cc34c5))
* **platform:** RemoveSelf returns when its PowerShell is ready ([#196](https://github.com/hieplam/horus/issues/196)) ([#243](https://github.com/hieplam/horus/issues/243)) ([4e29446](https://github.com/hieplam/horus/commit/4e294469b1bf7c79030408af6744f58407295727))
* **postgres:** the stub claim test starts both claims by an event, not a 0.5 s window ([#227](https://github.com/hieplam/horus/issues/227)) ([#228](https://github.com/hieplam/horus/issues/228)) ([afde9ea](https://github.com/hieplam/horus/commit/afde9ea418ac147319476517438769b06d528f06))
* **provision:** the install state of a speech workflow reads the speech folder ([#214](https://github.com/hieplam/horus/issues/214)) ([#217](https://github.com/hieplam/horus/issues/217)) ([7942985](https://github.com/hieplam/horus/commit/794298502307acb403429eaba32f6cff713a53f2))
* **speech:** read the transcript after 0.5 s of silence, and set the limit of speech-real from 240 measured files ([#223](https://github.com/hieplam/horus/issues/223)) ([#230](https://github.com/hieplam/horus/issues/230)) ([e7de5b3](https://github.com/hieplam/horus/commit/e7de5b3caed1e75acf4eaf3e3de7368a58f59605))
* **vi-speech:** say in text.rules how to count the words of the share ([#237](https://github.com/hieplam/horus/issues/237)) ([#244](https://github.com/hieplam/horus/issues/244)) ([d250ca3](https://github.com/hieplam/horus/commit/d250ca32120492c528703ba7197270067bf5feb5))
* **worker:** the worker takes the worker lock again after a restart of horus-db ([#224](https://github.com/hieplam/horus/issues/224)) ([#229](https://github.com/hieplam/horus/issues/229)) ([e29746c](https://github.com/hieplam/horus/commit/e29746c1e0e84a66d0a4cf027d43714d14eb168e))

## [0.1.1](https://github.com/hieplam/horus/compare/v0.1.0...v0.1.1) (2026-11-18)


### Bug Fixes

* **doctor:** check comfy-mcp and .mcp.json only in a clone ([#174](https://github.com/hieplam/horus/issues/174)) ([a43763a](https://github.com/hieplam/horus/commit/a43763a3beda359d6500349e7fa3d3d984803e6f))

## 0.1.0 (2026-11-16)


### Features

* **backend:** the comfy-cli backend installs ComfyUI on macOS ([#101](https://github.com/hieplam/horus/issues/101)) ([#113](https://github.com/hieplam/horus/issues/113)) ([bd4409c](https://github.com/hieplam/horus/commit/bd4409c5193032acdccc0ae7086bb29d540087d8))
* **backend:** the comfy-cli backend starts and stops ComfyUI on macOS ([#102](https://github.com/hieplam/horus/issues/102)) ([#116](https://github.com/hieplam/horus/issues/116)) ([88ea73a](https://github.com/hieplam/horus/commit/88ea73a5f501045db668e2545c5ea310a7e1fa73))
* **cli:** add horus doctor and horus setup, and finish the three layers ([#63](https://github.com/hieplam/horus/issues/63)) ([#78](https://github.com/hieplam/horus/issues/78)) ([999a4c3](https://github.com/hieplam/horus/commit/999a4c34c921387aeedaaeed1b417bf102360fd8))
* **cli:** horus comfy-mcp, and one .mcp.json for Windows and macOS ([#105](https://github.com/hieplam/horus/issues/105)) ([#118](https://github.com/hieplam/horus/issues/118)) ([b7b71cf](https://github.com/hieplam/horus/commit/b7b71cff0d976608af3f08ceeac412ec5b9333b9))
* **doctor:** a WARN line for the macOS privacy folders, and the address of HORUS_COMFYUI_URL ([#103](https://github.com/hieplam/horus/issues/103)) ([#115](https://github.com/hieplam/horus/issues/115)) ([250302f](https://github.com/hieplam/horus/commit/250302fc76205beb4b85cd46baeccc9bef184a4b))
* **install:** the install scripts and their CI jobs ([#139](https://github.com/hieplam/horus/issues/139)) ([#155](https://github.com/hieplam/horus/issues/155)) ([cc1a4e9](https://github.com/hieplam/horus/commit/cc1a4e91b58faa71e193780f649b8b3997bdf92c))
* **mcp:** install_workflow runs the setup plan after accept_setup ([#141](https://github.com/hieplam/horus/issues/141)) ([#158](https://github.com/hieplam/horus/issues/158)) ([2b2c54f](https://github.com/hieplam/horus/commit/2b2c54f62a1c751c0f3dc5757a5604f01ace5782))
* **register:** horus register -client claude|codex ([#142](https://github.com/hieplam/horus/issues/142)) ([#156](https://github.com/hieplam/horus/issues/156)) ([c41630e](https://github.com/hieplam/horus/commit/c41630e303ec6e56e2309d3fc8076d1e1fb9f000))
* **release:** horus version, release build and release-please ([#137](https://github.com/hieplam/horus/issues/137)) ([#151](https://github.com/hieplam/horus/issues/151)) ([32414fb](https://github.com/hieplam/horus/commit/32414fb3cb95b97024b9d1b38da3c77cee1e05b4))
* **settings:** a machine with only the program lists the built-in workflows ([#138](https://github.com/hieplam/horus/issues/138)) ([#152](https://github.com/hieplam/horus/issues/152)) ([d807449](https://github.com/hieplam/horus/commit/d807449d785e3a81d91ac90b2c1631f06e26d5e1))
* **setup:** the whole setup plan with package steps and -with-packages ([#140](https://github.com/hieplam/horus/issues/140)) ([#153](https://github.com/hieplam/horus/issues/153)) ([6dee6ca](https://github.com/hieplam/horus/commit/6dee6ca60c425c32b5b420b5534e3511d68bba57))
* **tools:** goal tool for Phase 4 and the baseline ([#136](https://github.com/hieplam/horus/issues/136)) ([#149](https://github.com/hieplam/horus/issues/149)) ([594b970](https://github.com/hieplam/horus/commit/594b970851dcdedb1dc40221252ff392d3d387ff))
* **uninstall:** horus uninstall ([#143](https://github.com/hieplam/horus/issues/143)) ([#160](https://github.com/hieplam/horus/issues/160)) ([aade064](https://github.com/hieplam/horus/commit/aade06467311d97a20d52def2c24698381f1af1c))


### Bug Fixes

* **docs:** lint-public finds nothing, and CI runs it ([#157](https://github.com/hieplam/horus/issues/157)) ([#159](https://github.com/hieplam/horus/issues/159)) ([1297e09](https://github.com/hieplam/horus/commit/1297e0956d685da1e72152b0697b03eda982f196))
* **doctor:** the handler runs the model check on the setup service ([#86](https://github.com/hieplam/horus/issues/86)) ([#94](https://github.com/hieplam/horus/issues/94)) ([64e93a6](https://github.com/hieplam/horus/commit/64e93a651ae0f26219eb0690132e836076c03383))
* **mcpserver:** describe_workflow uses the install_state rule of provision ([#88](https://github.com/hieplam/horus/issues/88)) ([#95](https://github.com/hieplam/horus/issues/95)) ([e8cfd6b](https://github.com/hieplam/horus/commit/e8cfd6ba3fcb8284674547f3332e19a1598ec896))
* **provision:** map the folder of a model file that is already present ([#126](https://github.com/hieplam/horus/issues/126)) ([1585e74](https://github.com/hieplam/horus/commit/1585e74999b66d04715816491cbef51717c77d8e))
* **tools:** the archtest rows need the three archtest tests to pass ([#80](https://github.com/hieplam/horus/issues/80)) ([#83](https://github.com/hieplam/horus/issues/83)) ([6789c49](https://github.com/hieplam/horus/commit/6789c49e64da14579a06daf1b8566f89de56a8c9))
* **tools:** the CI part reads the parity and go jobs ([#81](https://github.com/hieplam/horus/issues/81)) ([#84](https://github.com/hieplam/horus/issues/84)) ([9699bb8](https://github.com/hieplam/horus/commit/9699bb8d4a8fe4fb4df21e8b9d8f7fe0355a03f8))

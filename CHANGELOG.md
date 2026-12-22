## v0.7.0

### Features

- pick a model and reasoning effort for each role, per workspace and per job ([a6e9112](https://github.com/stonith404/umpteenth/commit/a6e9112f20efa450dcc3b36534b84c232238563b) by @stonith404)
- show open suggestions on the dashboard ([08cd219](https://github.com/stonith404/umpteenth/commit/08cd219bb0f341c9f214ff96d1ff823dfc191df3) by @stonith404)

### Bug Fixes

- bucket the dashboard's charts by the viewer's time zone instead of UTC ([cba344d](https://github.com/stonith404/umpteenth/commit/cba344d456a390b7638a2c3b4d0f4c0fb3c9e4f6) by @stonith404)
- check toolkit scripts and learnings against a changed instruction ([d7c6ea9](https://github.com/stonith404/umpteenth/commit/d7c6ea942a9833051743002e2b6d203f7d4734f1) by @stonith404)
- keep a changed instruction pending when reflection's fixes are rejected ([85c9bbc](https://github.com/stonith404/umpteenth/commit/85c9bbcaeea34e3f762e01377d16a6c69703ebbf) by @stonith404)
- let shadow runs accept playbook fixes for a changed instruction ([6f41f50](https://github.com/stonith404/umpteenth/commit/6f41f509a986b19a5921585440f40fe639708a9f) by @stonith404)
- send Gemini's thought signatures back with tool calls ([1f13519](https://github.com/stonith404/umpteenth/commit/1f135193d7b535ba097ab6acf21e9d109cd9f325) by @stonith404)
- let reasoning models think past the output cap of reflection and job compile ([302f139](https://github.com/stonith404/umpteenth/commit/302f13942d93f1bc8561ae491034dc1657bee6ae) by @stonith404)
- retry when an overloaded provider ends a stream ([f4bea64](https://github.com/stonith404/umpteenth/commit/f4bea642b9208a0214744acb780c150ffc697e90) by @stonith404)
- ask again when reflection leaves out its changes ([4a2219e](https://github.com/stonith404/umpteenth/commit/4a2219e0eedfa9624f80d4379969d4956af3141c) by @stonith404)
- keep a reflection that ends slightly over the playbook's budget ([b52b594](https://github.com/stonith404/umpteenth/commit/b52b5948df6af7adba6437031fc3fdb767f4983b) by @stonith404)
- refuse a CPU limit above what the Docker host has ([de41052](https://github.com/stonith404/umpteenth/commit/de4105253c9517a22ca594b0816517a60f458f1f) by @stonith404)
- tell a run with deleted events apart from one that made no calls when graduating a job ([40c3002](https://github.com/stonith404/umpteenth/commit/40c30024c5e95ae7ff6a7e273c43f6f311e46364) by @stonith404)

### Other

- bump Go to 1.27.5 ([a8faddf](https://github.com/stonith404/umpteenth/commit/a8faddf46ed384fc413c2c14afa426735eda72bf) by @stonith404)

### Dependencies

- **deps:** Bump taiki-e/install-action ([#38](https://github.com/stonith404/umpteenth/pull/38) by @dependabot[bot])

**Full Changelog**: https://github.com/stonith404/umpteenth/compare/v0.6.0...v0.7.0
## v0.6.0

### Features

- restyle the UI after the Cloudflare dashboard ([120a052](https://github.com/stonith404/umpteenth/commit/120a0521c266b1a47257a1658cfa165023297618) by @stonith404)
- restyle page layouts, headers, toolbars and settings cards ([03cc828](https://github.com/stonith404/umpteenth/commit/03cc828e02092355d84dabc29f0d8c64565cea9c) by @stonith404)
- Add host folders to jobs ([#27](https://github.com/stonith404/umpteenth/pull/27) by @dswd)

### Bug Fixes

- **mcp:** treat another issuer's OAuth metadata as no login when probing a server ([82ee574](https://github.com/stonith404/umpteenth/commit/82ee57466e06eb6de3b0366c0161b880131ebcf5) by @stonith404)
- set run event IDs through huma's IDString instead of the deprecated ID ([0e79d7c](https://github.com/stonith404/umpteenth/commit/0e79d7ce1082c9c1787346f4f56612a5d7115031) by @stonith404)
- let MCP clients stay signed in after the identity provider session ends ([06b9e8c](https://github.com/stonith404/umpteenth/commit/06b9e8c139a37da99699e8b735f387c5f50fdbaf) by @stonith404)
- match the pinned actions cell's hover colour to its row ([4659d84](https://github.com/stonith404/umpteenth/commit/4659d840920d4dfaf0f0ca40d44ffaf70f270b7a) by @stonith404)

### Other

- find cards by their heading again alongside settings sections ([0c3de8b](https://github.com/stonith404/umpteenth/commit/0c3de8b8ebed90690bd08503310832f210a9cfd8) by @stonith404)

### Dependencies

- **deps:** Bump taiki-e/install-action ([#24](https://github.com/stonith404/umpteenth/pull/24) by @dependabot[bot])
- **deps:** Bump the all-dependencies group with 3 updates ([#28](https://github.com/stonith404/umpteenth/pull/28) by @dependabot[bot])
- **deps:** Bump the "all-dependencies" group with 5 updates across multiple ecosystems ([#29](https://github.com/stonith404/umpteenth/pull/29) by @dependabot[bot])
- **deps:** Bump the "all-dependencies" group with 5 updates across multiple ecosystems ([#35](https://github.com/stonith404/umpteenth/pull/35) by @dependabot[bot])

**Full Changelog**: https://github.com/stonith404/umpteenth/compare/v0.5.0...v0.6.0
## v0.5.0

### Features

- add pause job button ([f6ba1de](https://github.com/stonith404/umpteenth/commit/f6ba1ded327fcbb193bdcfce316e360e9ee0b962) by @stonith404)
- **runner:** let main hand a case to the agent with ump handover ([2176e58](https://github.com/stonith404/umpteenth/commit/2176e58e7e012e4634ba101ec50572cd0de6944b) by @stonith404)
- **reflection:** graduate jobs with rare judgment steps and demote on frequent handovers ([5293f82](https://github.com/stonith404/umpteenth/commit/5293f82ffe5581dbff2fe7ce7cc42d5ec1bb3f76) by @stonith404)
- **frontend:** show handovers and the demotion cause ([e80d08c](https://github.com/stonith404/umpteenth/commit/e80d08c88d9d8633baf620bf2654730b0d7c8fe5) by @stonith404)

### Bug Fixes

- **agent:** mark runs that acted on no item as nothing to do ([4b39430](https://github.com/stonith404/umpteenth/commit/4b39430724820a937add4bc87e305c7350cccc41) by @stonith404)
- **jobs:** refuse a paused job's webhook on any replica ([7607809](https://github.com/stonith404/umpteenth/commit/76078096ce2c8dacfaa830876db421e88694483b) by @stonith404)

### Documentation

- document main script handovers ([60df223](https://github.com/stonith404/umpteenth/commit/60df223dd7d4cd75ac84cf834ee2a5e913fa8a67) by @stonith404)

### Other

- bump golangci-lint to v2.15.0 for Go 1.27.2 ([7078ba5](https://github.com/stonith404/umpteenth/commit/7078ba56e64fcd6809301a2df399758e10e22a31) by @stonith404)
- find Select triggers by their combobox role ([e3a7e38](https://github.com/stonith404/umpteenth/commit/e3a7e38a79af2938c9698e174959fd99fef515fb) by @stonith404)

### Dependencies

- **deps:** bump taiki-e/install-action ([#20](https://github.com/stonith404/umpteenth/pull/20) by @dependabot[bot])
- **deps:** Bump the "all-dependencies" group with 4 updates across multiple ecosystems ([#22](https://github.com/stonith404/umpteenth/pull/22) by @dependabot[bot])

**Full Changelog**: https://github.com/stonith404/umpteenth/compare/v0.4.0...v0.5.0
## v0.4.0

### Features

- let jobs keep state without being asked ([31bb6b5](https://github.com/stonith404/umpteenth/commit/31bb6b55ba27883dd8bbdc1781c978f98f00d282) by @stonith404)
- trust custom CA certificates in the server, sandboxes and image builds ([0258fd7](https://github.com/stonith404/umpteenth/commit/0258fd77471e02b610d954e4b134ec302f08203f) by @stonith404)
- **auth:** make the oidc groups claim configurable ([6e28523](https://github.com/stonith404/umpteenth/commit/6e28523a527e0f405f2937faf3f7fffa291b6b5e) by @stonith404)

### Bug Fixes

- let MCP servers turn off the OAuth resource parameter for Entra ID logins ([31a5a8b](https://github.com/stonith404/umpteenth/commit/31a5a8bb525824c9e92a3a6c00496c5caeb6ccf7) by @stonith404)
- let OpenAI-compatible providers call the Responses API ([1db84ce](https://github.com/stonith404/umpteenth/commit/1db84ceaa3cf0bbc83e504f4de6eb31682b548f4) by @stonith404)

### Documentation

- update landing page wording ([a9b9fa4](https://github.com/stonith404/umpteenth/commit/a9b9fa486f774486d2a317910741a526871a94aa) by @stonith404)

### Other

- add development image push script ([9ae4a51](https://github.com/stonith404/umpteenth/commit/9ae4a51446001e76fb79db43ac8559a6fab7246b) by @stonith404)
- drop the base URL presets from the provider dialog ([1e72eeb](https://github.com/stonith404/umpteenth/commit/1e72eeb729034e6e8d74afb986f4eabfe3eea0ba) by @stonith404)
- drop the assertion on the removed provider dialog hint ([d29ce3f](https://github.com/stonith404/umpteenth/commit/d29ce3f4b499443b461528441f356636ee1f0fb0) by @stonith404)

### Dependencies

- **deps:** bump the all-dependencies group in /backend with 4 updates ([#17](https://github.com/stonith404/umpteenth/pull/17) by @dependabot[bot])

**Full Changelog**: https://github.com/stonith404/umpteenth/compare/v0.3.0...v0.4.0
## v0.3.0

### Features

- ship python requests in the sandbox image ([a271511](https://github.com/stonith404/umpteenth/commit/a271511a52b02109c7ee96d5302f3d4dd1cbc4b1) by @stonith404)
- tell the agent its run limits ([872c839](https://github.com/stonith404/umpteenth/commit/872c839517274b8e57d5ec2e7b293e8ed1e6a9d7) by @stonith404)
- let reflection suggest job changes to the owner ([41b5cbb](https://github.com/stonith404/umpteenth/commit/41b5cbbf2e5b9d7e38261f1b4df5220aad9b8f79) by @stonith404)

### Bug Fixes

- add network instructions to system prompt ([bb007d4](https://github.com/stonith404/umpteenth/commit/bb007d48ad201bde4a7291f273a274b74d73d219) by @stonith404)
- detect Podman containers when resolving the sandbox broker ([#12](https://github.com/stonith404/umpteenth/pull/12) by @odiroot)
- compile success criteria as the end state the run leaves ([c60a037](https://github.com/stonith404/umpteenth/commit/c60a03733d16173a38079bf73061797a06b86058) by @stonith404)
- derive the schedule text from cron and timezone ([73ab059](https://github.com/stonith404/umpteenth/commit/73ab0590555b30cef11e044d9d83330c7c43b082) by @stonith404)
- keep the agent to what the job asks and report conflicts to the owner ([a888cdb](https://github.com/stonith404/umpteenth/commit/a888cdb71e01d572e65634434848aa7ae2fe7272) by @stonith404)
- keep requirements and run data out of reflection's learnings and scripts ([7118402](https://github.com/stonith404/umpteenth/commit/7118402e7989f8d9e4b2289025d324b577a2105e) by @stonith404)
- move software installs into the job's dockerfile ([0cb36b7](https://github.com/stonith404/umpteenth/commit/0cb36b7d872323d368de683a704e42ca0c8b16ba) by @stonith404)
- graduate jobs only on runs that did the job's work ([0b2f15d](https://github.com/stonith404/umpteenth/commit/0b2f15d9fe504edd668ca216ba63309757420e1e) by @stonith404)

### Performance Improvements

- connect the MCP servers of scripted runs on first use ([066362e](https://github.com/stonith404/umpteenth/commit/066362ee3cd9dc5189c271cb00023dbf5d4b1a11) by @stonith404)

### Documentation

- document owner suggestions, graduation on working runs and the other job quality changes ([31435fb](https://github.com/stonith404/umpteenth/commit/31435fbd4f5fd80d9c5d0d437a99b4a9e7b1cffc) by @stonith404)

### Other

- hold openai-go at v3.66.0 in dependabot ([1f0e9d9](https://github.com/stonith404/umpteenth/commit/1f0e9d956a2f4a677c02a46340a4b823a655803c) by @stonith404)
- shorten the llm prompts ([4697819](https://github.com/stonith404/umpteenth/commit/4697819de31933d8567d6c7c18bbbcaaeace9671) by @stonith404)

### Dependencies

- **deps:** bump taiki-e/install-action ([#14](https://github.com/stonith404/umpteenth/pull/14) by @dependabot[bot])

**Full Changelog**: https://github.com/stonith404/umpteenth/compare/v0.2.0...v0.3.0
## v0.2.0

### Features

- add support for attaching Skills to jobs ([fc6f863](https://github.com/stonith404/umpteenth/commit/fc6f863d056b177ded9f68c37d262acb2b46d204) by @stonith404)
- add an MCP server for agents ([5f22bf6](https://github.com/stonith404/umpteenth/commit/5f22bf6ebda587237c72548e51daed1108103547) by @stonith404)
- add search docs MCP tool ([329ea5a](https://github.com/stonith404/umpteenth/commit/329ea5a19c7277ca206be0797e27980da4add5ac) by @stonith404)
- improve learned tab layout ([dbd699a](https://github.com/stonith404/umpteenth/commit/dbd699a2cf360bdf26f2ee9d9c96ac07f67181ba) by @stonith404)

### Bug Fixes

- flashing of pages because of loading state ([0510b90](https://github.com/stonith404/umpteenth/commit/0510b901b7ba5c914d6e95485181acfd4df2d6f1) by @stonith404)
- bind provider and MCP credentials to their destinations ([43fb534](https://github.com/stonith404/umpteenth/commit/43fb53449b7d5a9d365d39f0c6a4e565a2e283f1) by @stonith404)
- revoke unauthorized workspace invites ([03d1ccd](https://github.com/stonith404/umpteenth/commit/03d1ccd6dc1a6e35fac7c60fa4343b69f9ad27a4) by @stonith404)
- harden sandbox networking and image builds ([d672249](https://github.com/stonith404/umpteenth/commit/d672249908f7b6330109b2f504964c7e7ecc1933) by @stonith404)
- mount a full sysfs on kind nodes for user namespace pods ([8bca263](https://github.com/stonith404/umpteenth/commit/8bca263d289fc892408e06b342e7f0dfbd5c57e9) by @stonith404)

### Documentation

- add docs for Skills ([9a1d9f5](https://github.com/stonith404/umpteenth/commit/9a1d9f5ef02f7aa26379faadeea4de85bfca2c87) by @stonith404)

### Other

- upgrade to SvelteKit 3 ([f976039](https://github.com/stonith404/umpteenth/commit/f9760397af35ac73935e865046a23c569e57342b) by @stonith404)
- fix flaky unit test ([0a0edfe](https://github.com/stonith404/umpteenth/commit/0a0edfee4790361b7dd985a3921ae9f8159883b4) by @stonith404)

### Dependencies

- **deps:** bump github.com/go-jose/go-jose/v4 ([#7](https://github.com/stonith404/umpteenth/pull/7) by @dependabot[bot])

**Full Changelog**: https://github.com/stonith404/umpteenth/compare/v0.1.0...v0.2.0
## v0.1.0

### Features

- add internal passkey authentication ([5a2435b](https://github.com/stonith404/umpteenth/commit/5a2435b6b8c439f8029ab1784a9dae228397fb2e) by @stonith404)

### Bug Fixes

- only deploy the docs and publish next images from the main branch ([355c31b](https://github.com/stonith404/umpteenth/commit/355c31b4617920f008f7b717aa31ac5ad8a47263) by @stonith404)
- label free-form learning kinds safely and stop attributing combined diffs to one proposal ([457016f](https://github.com/stonith404/umpteenth/commit/457016f97a327298eb0d825e8bf4fb65562e7aed) by @stonith404)
- reject API token expiries too far ahead for browsers to show ([0e3dab3](https://github.com/stonith404/umpteenth/commit/0e3dab3dcd64347ead78433b09e5d5621db7df24) by @stonith404)
- load every provider page for the model pickers ([17106c2](https://github.com/stonith404/umpteenth/commit/17106c2b2d42c3ac58e94d0eeea460d922790cbb) by @stonith404)
- keep catalog-following models locked while the catalog loads ([82ad4be](https://github.com/stonith404/umpteenth/commit/82ad4be5e5357b11db5858328698dc6471db45d5) by @stonith404)
- only show a provider test result next to the model it tested ([026549d](https://github.com/stonith404/umpteenth/commit/026549dd0035abc11d91e6e27ae4d4d9737f1b32) by @stonith404)
- require an API key for providers on an official API ([ed644f4](https://github.com/stonith404/umpteenth/commit/ed644f4a6634a3c937c45687c5ccb80ff2cca40d) by @stonith404)
- stop state saves from overwriting keys changed meanwhile ([5917d52](https://github.com/stonith404/umpteenth/commit/5917d524afe507da38cccc3dcbd1d318cb25cf24) by @stonith404)
- keep dialogs open while their save is pending ([904c698](https://github.com/stonith404/umpteenth/commit/904c698d902780d2bb6bcade1a76e27d7a90a66f) by @stonith404)
- rate limit job compiles and stdio MCP server tests per person ([4edc1cd](https://github.com/stonith404/umpteenth/commit/4edc1cd9f44b8beab3e37d0336defbf54e8d8227) by @stonith404)
- deduplicate discovered OAuth scopes in linear time ([afdbecf](https://github.com/stonith404/umpteenth/commit/afdbecfb814c13634fd065bee5782eddbaf97189) by @stonith404)
- retry storing refreshed MCP OAuth tokens instead of dropping them ([b6759a3](https://github.com/stonith404/umpteenth/commit/b6759a307b1f33083c050d01d92c2a29ea75d92f) by @stonith404)
- bind MCP OAuth logins to the server URL and client they started for ([657d4b8](https://github.com/stonith404/umpteenth/commit/657d4b8b7b564f6941f340134fe8510b221af7da) by @stonith404)
- judge zoned IPv6 destinations by the address they reach in egress checks ([83a8275](https://github.com/stonith404/umpteenth/commit/83a827590f4aa6d7f4d4090b07ba5156584b5f09) by @stonith404)
- bypass the environment proxy in egress-guarded clients ([5595f9e](https://github.com/stonith404/umpteenth/commit/5595f9e51e122244278604191bede937b74d56d3) by @stonith404)
- treat webhook redirects as rejected deliveries instead of following them ([de41aab](https://github.com/stonith404/umpteenth/commit/de41aaba177f3d123953cc706d7a91f67f12ff92) by @stonith404)
- log only the start of failure reasons a sandbox reports ([914ddbf](https://github.com/stonith404/umpteenth/commit/914ddbfd435c989cdd87a99b98c200f359aa2680) by @stonith404)
- close both ends of a proxy tunnel once either direction ends ([643599d](https://github.com/stonith404/umpteenth/commit/643599d960e47e4a2f0e80e94dd3e96cfb5fc91a) by @stonith404)
- bound the broker requests a run may queue and refuse the rest with 429 ([98d2886](https://github.com/stonith404/umpteenth/commit/98d2886da2361f3480b8417fa4310c9390110360) by @stonith404)
- cap the hosts a proxy grant remembers at the timeline limit ([ec301fe](https://github.com/stonith404/umpteenth/commit/ec301fee43e226ddd722e71c74d48d31563183b4) by @stonith404)
- run the read-only ump copy for root execs on Kubernetes ([a3c7576](https://github.com/stonith404/umpteenth/commit/a3c7576ae64590cd331630535f6c57d85bdfef0d) by @stonith404)
- archive sandbox directories as the agent on Kubernetes ([e27fc12](https://github.com/stonith404/umpteenth/commit/e27fc12387667d68525e87e6c2275790065d4ade) by @stonith404)
- create exec shim pid files without following planted symlinks ([a4bca36](https://github.com/stonith404/umpteenth/commit/a4bca3670c8f52610f5eb0c7b0ec563aaabfbdd6) by @stonith404)
- probe the configured server host in the healthcheck ([ed6412a](https://github.com/stonith404/umpteenth/commit/ed6412a648e09a48cadeb3b73116853e017d072f) by @stonith404)
- honor Accept-Encoding quality values for precompressed assets ([9b1e51a](https://github.com/stonith404/umpteenth/commit/9b1e51add61b84f47c6255ed467a499c9cf5829a) by @stonith404)
- log and tag handler errors with the request ID ([04d1070](https://github.com/stonith404/umpteenth/commit/04d10708aa36d4e53ff5f0ccd711ed331e8636b3) by @stonith404)
- reject provider base URLs that carry credentials ([32ff7de](https://github.com/stonith404/umpteenth/commit/32ff7de94770da0cd86de02da54e13ee0198d158) by @stonith404)
- cap the tool calls of one model answer ([12b6b41](https://github.com/stonith404/umpteenth/commit/12b6b417de53426a91a4353bed5d544e01b4ff8c) by @stonith404)
- batch and bound live tool output events ([f171706](https://github.com/stonith404/umpteenth/commit/f1717067a689d8d2cf9a468db6d81eea26104620) by @stonith404)
- arm a job's new schedule alarm before dropping the pending one ([5e2bd15](https://github.com/stonith404/umpteenth/commit/5e2bd150a909e1753d49a341246f63f879f9612f) by @stonith404)
- queue runs the job actor lost track of under the queue policy ([11a6f4f](https://github.com/stonith404/umpteenth/commit/11a6f4f2ff7537a04db06390e8c9df2576f4eb99) by @stonith404)
- retry a failed run submission with a job actor alarm ([a392b76](https://github.com/stonith404/umpteenth/commit/a392b76d09d09dbe9752025bf553809b8d0dda5f) by @stonith404)
- decline run tasks on replicas without a sandbox adapter so they reroute ([d7f309b](https://github.com/stonith404/umpteenth/commit/d7f309b30b6620b087d6344bedb130f288d98984) by @stonith404)
- record a reflection's spend and result together and retry a failed write ([3f8dc84](https://github.com/stonith404/umpteenth/commit/3f8dc843d8be6a7419a48c09ded3538852624bd0) by @stonith404)
- create an MCP tool's schema editor only once its row opens ([7c03153](https://github.com/stonith404/umpteenth/commit/7c03153384262fe3428bff632b05ef29befd5cca) by @stonith404)
- cap the lines a diff view renders ([7a85ae6](https://github.com/stonith404/umpteenth/commit/7a85ae6e3a9befc522e719eeeb6775d08fd1ae93) by @stonith404)
- keep new-job drafts per user and workspace and drop them on sign-out ([740cf3a](https://github.com/stonith404/umpteenth/commit/740cf3aa9172d118fde83fdc05914961c50e9472) by @stonith404)
- follow background reflection changes on the environment tab ([353042a](https://github.com/stonith404/umpteenth/commit/353042a4f157ef79beebd122da76caa99b8082f6) by @stonith404)
- stop job settings cards from overwriting changes saved elsewhere ([521c6f5](https://github.com/stonith404/umpteenth/commit/521c6f501bba8908f68da2b4240f3be62952fd7a) by @stonith404)
- let only one person join through an invite link accepted concurrently ([cde672a](https://github.com/stonith404/umpteenth/commit/cde672af00da33c11733eb8e756d63714465105a) by @stonith404)
- keep a workspace owner when a handover races a role change or removal ([f6077d7](https://github.com/stonith404/umpteenth/commit/f6077d775be8c9494349db63d74c1a7771dbed6a) by @stonith404)
- keep email invites pending so they don't reveal which addresses have an account ([6b909f7](https://github.com/stonith404/umpteenth/commit/6b909f72299ee976985565b687146640b4026363) by @stonith404)
- end the session on the server when signing out or deactivating a user ([104bbcc](https://github.com/stonith404/umpteenth/commit/104bbccc0aa33c692f8a3a3ff658ddfcf8f6b623) by @stonith404)
- tie listed GitHub names to their holders on start instead of at first sign-in ([90b8d7e](https://github.com/stonith404/umpteenth/commit/90b8d7efa2ed72757af11bbe210ff307de96249f) by @stonith404)
- fail a broker connect whose endpoint the engine does not report ([85c8c0e](https://github.com/stonith404/umpteenth/commit/85c8c0ed238eb242bc289c25e93c58c2e4fd022a) by @stonith404)
- route image builds only to replicas that have a builder ([3cdf279](https://github.com/stonith404/umpteenth/commit/3cdf27924ea55516c50803500b5c7a6584e524e2) by @stonith404)
- refuse every private address in the egress proxy while Kubernetes cluster ranges are unset ([a7cd9b0](https://github.com/stonith404/umpteenth/commit/a7cd9b00cd3926ae5e2d495ebe42133ead2ff2d9) by @stonith404)
- reuse unfinished image builds and cap them per job ([80479a6](https://github.com/stonith404/umpteenth/commit/80479a67c5c8850d015380e67a138ee48814dd49) by @stonith404)
- keep job image builds from fetching sources past the egress proxy ([fed93b0](https://github.com/stonith404/umpteenth/commit/fed93b09b6d16a0db240b6733c95992bb8506a50) by @stonith404)
- count only the work a stopped demo run did before the stop ([6ea2368](https://github.com/stonith404/umpteenth/commit/6ea23687dd524434b8737fc8db419f4fe0f09b05) by @stonith404)
- improve text width on login page and empty states ([dd85d5e](https://github.com/stonith404/umpteenth/commit/dd85d5e53603421f0358bc9d35ed5e3802093c42) by @stonith404)

### Documentation

- simplify example config ([1ca3730](https://github.com/stonith404/umpteenth/commit/1ca3730ae3a19bac4ef85f8a9458fda8f1ff6b98) by @stonith404)

### Other

- add clusterRanges to test setup ([228505a](https://github.com/stonith404/umpteenth/commit/228505a57d82f46af7690ce671e87309c512b639) by @stonith404)
- adapt config.yml validation tests ([7e0499c](https://github.com/stonith404/umpteenth/commit/7e0499c24864b19d97f03ae9b9c2f090655a6e28) by @stonith404)


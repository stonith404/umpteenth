## v0.8.0

### Features

- limit the disk space of Kubernetes sandboxes ([5e94d51](https://github.com/stonith404/umpteenth/commit/5e94d51c39e1202b3cad0862f9148182451b9349) by @stonith404)
- add Helm values for a hosted installation ([ebdf0ca](https://github.com/stonith404/umpteenth/commit/ebdf0ca5b85ab492d8a02425c38e942580c9e8c9) by @stonith404)
- limit parallel runs per workspace owner and cap job limits ([2a38d66](https://github.com/stonith404/umpteenth/commit/2a38d66829919ed46b5c3982b65c9ee394edc0a7) by @stonith404)
- let operators block ports for sandboxes and log the hosts they connect to ([e946cb7](https://github.com/stonith404/umpteenth/commit/e946cb74fe8199b3d26043d180ad44af2b661f27) by @stonith404)
- limit the storage a workspace owner's runs and skills take up ([71f4c80](https://github.com/stonith404/umpteenth/commit/71f4c80893db1c1f94c14d8324b57749bdc877ab) by @stonith404)

### Bug Fixes

- recognize a Kubernetes sandbox that ran out of memory under gVisor or was evicted ([7cdf828](https://github.com/stonith404/umpteenth/commit/7cdf8288e536ecc84829a315f209c5a97ebb7cf5) by @stonith404)
- don't propose a Dockerfile when the sandbox backend can't build images ([6f0f251](https://github.com/stonith404/umpteenth/commit/6f0f25112785b8b3d44b706d9ba15617bcee7ed2) by @stonith404)
- don't download a base image again for every image build ([5efc29a](https://github.com/stonith404/umpteenth/commit/5efc29af61382089eababbfeab68ff6e247d0571) by @stonith404)
- show the current status of runs that change while a page loads ([7048e87](https://github.com/stonith404/umpteenth/commit/7048e870235525e061f60786bfb90a56981c93c7) by @stonith404)
- refuse job images on private registries with the Kubernetes adapter ([c401167](https://github.com/stonith404/umpteenth/commit/c40116774479a337f66f55031b87ea3ee514555c) by @stonith404)
- refuse triggers while too many runs of a workspace owner are waiting ([e12795a](https://github.com/stonith404/umpteenth/commit/e12795a2d9a00dfa63f0bdb6741813bbb87fdfc8) by @stonith404)
- refuse run files that unpack beyond the size limit ([b9b15fd](https://github.com/stonith404/umpteenth/commit/b9b15fdbd0108b46f777170f3fd154beb13d0558) by @stonith404)
- bound the memory a sandbox can take on the broker with unfinished requests ([e288a9f](https://github.com/stonith404/umpteenth/commit/e288a9ff8ce121c91abb19405871519e0dcf186f) by @stonith404)
- ask before an invite adds someone to a workspace ([22c5251](https://github.com/stonith404/umpteenth/commit/22c5251c79febded36d5a726c6c2f3c6934f5c41) by @stonith404)
- stop the jobs of a workspace once all its members are deactivated ([958def5](https://github.com/stonith404/umpteenth/commit/958def5ee3ae821c8832df941c2023ae08005db7) by @stonith404)
- limit how many live views one person has open ([395bcf4](https://github.com/stonith404/umpteenth/commit/395bcf459d545ec7b7d51c53b207c2bd77d5461d) by @stonith404)
- count MCP server tests, compiles and skill imports per person instead of per workspace ([7010d43](https://github.com/stonith404/umpteenth/commit/7010d4373cc950b6ebc08aa204f7ab2200d26bfe) by @stonith404)
- refuse sandbox images that let the agent replace the ump CLI ([82651c6](https://github.com/stonith404/umpteenth/commit/82651c64e4eb433e9f3724d5c1e4f61f3f0adc0c) by @stonith404)
- make the new owner of a workspace agree to a handover ([cda1451](https://github.com/stonith404/umpteenth/commit/cda145113bed701f73c3599371322b7c49b36f8c) by @stonith404)
- refuse model answers with an event that takes far more memory than its size ([4b4cc49](https://github.com/stonith404/umpteenth/commit/4b4cc49e5f31b3f1e9bfff59f7e0d8eef0fdbd34) by @stonith404)
- keep overlong redirects out of unfinished sign-ins ([0a656be](https://github.com/stonith404/umpteenth/commit/0a656bee1bfd143c2469c7b67ded24ca9fe46252) by @stonith404)
- end sign-in links when their creator is no longer an instance admin ([c130e2d](https://github.com/stonith404/umpteenth/commit/c130e2d4180ff7e679cf0c4b22b1cc2358efe070) by @stonith404)
- close connections that announce a request body and never send it ([c4aedcc](https://github.com/stonith404/umpteenth/commit/c4aedcc9da111f1905302ae8036bdf63dc8a22e3) by @stonith404)
- send frontend files in pieces and end downloads that stall ([1ecf755](https://github.com/stonith404/umpteenth/commit/1ecf755ed46dc5d5408ad7070110ceafe640bcdd) by @stonith404)
- refuse billing managers of a listed GitHub organization ([328d70e](https://github.com/stonith404/umpteenth/commit/328d70e14bb2ca9dbebf44f52dde900c5b2798c7) by @stonith404)
- match email invites only to the address they were sent to ([cbe2c5d](https://github.com/stonith404/umpteenth/commit/cbe2c5d6946027774cd80ad8365f3311a172579b) by @stonith404)
- stop running an unpinned npm package when dependencies are installed ([87633c9](https://github.com/stonith404/umpteenth/commit/87633c941facf930ad54b12c96e94728c5d0e272) by @stonith404)
- apply the answer limits to parts of a model answer that arrive in its first or last event ([96ac12e](https://github.com/stonith404/umpteenth/commit/96ac12edc9736c9362a3c1427c9da074f9923e42) by @stonith404)
- cap how much the tool results of one turn add to the conversation ([4bc31dc](https://github.com/stonith404/umpteenth/commit/4bc31dc8fc225de576b8b8d2baf9cbe8837d0008) by @stonith404)
- bound the result of read_file so a file of short lines doesn't grow to many times its size ([2db6cbf](https://github.com/stonith404/umpteenth/commit/2db6cbfed13b664f490faf473c901fa04ed8584f) by @stonith404)
- end a run whose conversation keeps growing although it should have been compacted ([62cc9d0](https://github.com/stonith404/umpteenth/commit/62cc9d0e001ef0b9d940c1fd6860640707ea947a) by @stonith404)
- keep running when a server reports an absurdly large context window ([cd9eb7d](https://github.com/stonith404/umpteenth/commit/cd9eb7d9c8bb5c267a4238f49052c41cfd9d0bee) by @stonith404)
- count repeated statuses in the model filter once ([db16d87](https://github.com/stonith404/umpteenth/commit/db16d87e523288088eadfb1b42bc9cebb27b298a) by @stonith404)
- refuse model answers with oversized tool call IDs, tool names or model names ([a7be031](https://github.com/stonith404/umpteenth/commit/a7be031d83aac3b869a56e0030b2e2729356b284) by @stonith404)
- cut long error messages of model servers ([ed44cae](https://github.com/stonith404/umpteenth/commit/ed44caed79d120b96d03ac9a3f03e2ceb111a066) by @stonith404)
- shorten deeply nested timeline payloads without copying them once per level ([bc43bc3](https://github.com/stonith404/umpteenth/commit/bc43bc3a70109f0f9eff657265feced0ee71a785) by @stonith404)
- refuse model lists that take far more memory than any real one ([692b238](https://github.com/stonith404/umpteenth/commit/692b238ff7ca0e56310c3485c1ab109607037f92) by @stonith404)
- limit how often a person can add, sync and test providers ([ded77df](https://github.com/stonith404/umpteenth/commit/ded77df8709ca780bf95803c5a72ef2b5ed0ba8f) by @stonith404)
- cut the summary and error of a run to a length the runs list can hold ([a00535b](https://github.com/stonith404/umpteenth/commit/a00535b3fab319037c0c2d91c72bf82a2bb933b6) by @stonith404)
- refuse responses whose headers would take tens of megabytes of memory ([3d50e7c](https://github.com/stonith404/umpteenth/commit/3d50e7c56efce40c4d6c3b3c9aece2e4040f3394) by @stonith404)
- answer an MCP tool call with an error instead of crashing when the response is too large ([d415e80](https://github.com/stonith404/umpteenth/commit/d415e80f8cf290f24a835ba166f536e9cacec2ce) by @stonith404)
- refuse JSON-RPC batches on the MCP endpoint, whose answers piled up in memory ([ad6e1ce](https://github.com/stonith404/umpteenth/commit/ad6e1ced5603194a9885f362e5e989c5a98a8ce3) by @stonith404)
- refuse MCP servers whose referenced secrets expand to more than 1 MiB ([9eb7bf4](https://github.com/stonith404/umpteenth/commit/9eb7bf4bcb90e488f1e5f409e39912d622a7ca42) by @stonith404)
- limit how many secrets a job maps and stop loading their values to list them ([8751f02](https://github.com/stonith404/umpteenth/commit/8751f02d137e396e93581f177d2bc01bd647d2e9) by @stonith404)
- refuse messages of MCP servers over 4 MiB or with more than 100,000 values ([15c24aa](https://github.com/stonith404/umpteenth/commit/15c24aa1f625f345499dc1c71f8cdc7da133e47e) by @stonith404)
- limit tests of HTTP MCP servers per person like tests of stdio servers ([47ac48a](https://github.com/stonith404/umpteenth/commit/47ac48a9bc3cf1c35573ec05b341e6c32abecbe7) by @stonith404)
- leave out tools of MCP servers with names over 128 bytes ([d2b227a](https://github.com/stonith404/umpteenth/commit/d2b227a96f5162062bc817f93f85dfe41393ea99) by @stonith404)
- count everything MCP servers list toward a run's limit and lower it to 1 MiB ([6833004](https://github.com/stonith404/umpteenth/commit/683300497319533ca7faf3279f4c6fbd05acaf6a) by @stonith404)
- don't cache the tool list of an MCP server over 256 KiB ([08d8c99](https://github.com/stonith404/umpteenth/commit/08d8c9903db1cf24dfe16ffd9085643d10eff02d) by @stonith404)
- limit the settings of an MCP server and how many servers a job has ([f703a15](https://github.com/stonith404/umpteenth/commit/f703a151684ab3a542acf611f1a5b42794e4428a) by @stonith404)
- refuse ump llm schemas over 128 KiB ([f8f22ee](https://github.com/stonith404/umpteenth/commit/f8f22ee4547d33f6dfa0c6249c1ecc999bd79e9b) by @stonith404)
- close the sessions of MCP servers that stop answering, so their runs can end ([7d0aa00](https://github.com/stonith404/umpteenth/commit/7d0aa00d74e32b2708c448934bce0a94624f2587) by @stonith404)
- cut off MCP servers that send requests without taking the replies ([ffe3491](https://github.com/stonith404/umpteenth/commit/ffe3491082bd3acd9f0905481951af8ee001f4b9) by @stonith404)
- keep the URLs of MCP servers, which can hold API keys, out of the errors sandboxes see ([99bd1ac](https://github.com/stonith404/umpteenth/commit/99bd1ac525b65f492c1451ab8e02a603c2eae311) by @stonith404)
- only use a configured OAuth client of an MCP server with the authorization server it belongs to ([e06b5d1](https://github.com/stonith404/umpteenth/commit/e06b5d14540fa8dc616eb8b9a6afc8d19c54390d) by @stonith404)
- don't list the tools of an MCP server again without limits when it refuses a call ([6741c8d](https://github.com/stonith404/umpteenth/commit/6741c8d8490c375e887f5a65c72ed5051160982b) by @stonith404)
- load the playbooks of the jobs list one at a time ([74aedff](https://github.com/stonith404/umpteenth/commit/74aedff0149d1d9d50896ce482788b733043e0d7) by @stonith404)
- limit the size of a job's spec, which the jobs list loads for every job ([7c70dcf](https://github.com/stonith404/umpteenth/commit/7c70dcfd03aab670e8d0854585ac868925f2253e) by @stonith404)
- keep slow searches from taking up every database connection ([609e990](https://github.com/stonith404/umpteenth/commit/609e990f2dc44632e538dec036cf1e4b1582fed5) by @stonith404)
- read files stored in the database piece by piece, so slow downloads don't fill the memory ([576e726](https://github.com/stonith404/umpteenth/commit/576e726f3befec3f13ead199261d5806f1236dbe) by @stonith404)
- send the events of a run in smaller batches, which take the server less memory ([449df27](https://github.com/stonith404/umpteenth/commit/449df271b9e71df20242d4ab56e0cb50d4b39c9c) by @stonith404)
- limit how many requests one person has in flight, so slow readers don't fill the memory ([4da9b51](https://github.com/stonith404/umpteenth/commit/4da9b5197c597548d7670ea184096f7bdb19ddda) by @stonith404)
- keep at most 1,000 artifacts of a run ([98d0f90](https://github.com/stonith404/umpteenth/commit/98d0f908b474c791bda96721075184f660c33a1e) by @stonith404)
- hold webhooks to the limits on waiting runs and storage ([b916e1f](https://github.com/stonith404/umpteenth/commit/b916e1f579cab496d8bfec87faff9738a7423556) by @stonith404)
- refuse a handover that takes the new owner over their limits ([c13c639](https://github.com/stonith404/umpteenth/commit/c13c639ab29f72f32bc807cfe92c5bb17854f682) by @stonith404)
- count the inputs and outputs of runs towards their owner's storage ([b994043](https://github.com/stonith404/umpteenth/commit/b99404341c15d473afc29104d278ee3f97873a1a) by @stonith404)
- count job state and playbooks towards their owner's storage, and delete them with their job ([56d7a2c](https://github.com/stonith404/umpteenth/commit/56d7a2c68ab18c5422e1c9ed6b456d80c19bbfa1) by @stonith404)
- skip artifacts whose name isn't valid UTF-8, which kept the other files of a run from being stored or counted ([6577980](https://github.com/stonith404/umpteenth/commit/657798059e29c4c3ea3b740b4f11d900d29cf64d) by @stonith404)
- stop a run whose workspace was deleted while it started ([3a82786](https://github.com/stonith404/umpteenth/commit/3a827867cfe64051c2cb4fc4aab3df0257c2b0cf) by @stonith404)
- replace the secrets of a job in one pass before learning from a run ([c08a38a](https://github.com/stonith404/umpteenth/commit/c08a38a410168626a99a2e2f7feec3a8d4566bc9) by @stonith404)
- limit the checks of a hand-saved playbook and how much of an output a failed check repeats ([0580864](https://github.com/stonith404/umpteenth/commit/05808642b8277ec65ebcdc676943dd7b20915b19) by @stonith404)
- limit how many skills one person uploads, imports or downloads at once ([ae03ff2](https://github.com/stonith404/umpteenth/commit/ae03ff26694914f11f75ead96e12ac286e655a77) by @stonith404)
- leave the files of skills out of their list ([43b143b](https://github.com/stonith404/umpteenth/commit/43b143b02e36148428b4e0f26545ae0c2b172ee2) by @stonith404)
- refuse to import from a repository with an endless number of skills ([1399aa4](https://github.com/stonith404/umpteenth/commit/1399aa4a79c541946782447fc131da5d1fad6824) by @stonith404)
- read which scripts of a run install software in one pass, so a long run can't hold up learning for hours ([f4d6fc6](https://github.com/stonith404/umpteenth/commit/f4d6fc6301d4ae29da3bc1952edd520b1adce805) by @stonith404)
- don't learn from a run with more events than fit in memory ([bb9c856](https://github.com/stonith404/umpteenth/commit/bb9c85631f814c1f792eab1116a694e7a0c8ee61) by @stonith404)
- hold a Dockerfile change of reflection for review when the job has a stdio MCP server with credentials ([9641223](https://github.com/stonith404/umpteenth/commit/9641223ac490e032cda33afdfcb52a4833bfec19) by @stonith404)
- write out every image source of a Dockerfile before Docker builds it ([f8f413a](https://github.com/stonith404/umpteenth/commit/f8f413a21ca68f755a426dae8b72c066dac1aff6) by @stonith404)
- refuse base images with an ONBUILD trigger inside another one ([98653cb](https://github.com/stonith404/umpteenth/commit/98653cb7bf29d61f0faba459b05fbd34b4d04e90) by @stonith404)
- build job images on Kubernetes only from the images Umpteenth checked ([6c5947b](https://github.com/stonith404/umpteenth/commit/6c5947b0ac621ca2fc8e7a81bf3e4cfe66dd67e9) by @stonith404)
- refuse Dockerfiles that build on a job image instead of looking it up on Docker Hub ([07fc6e5](https://github.com/stonith404/umpteenth/commit/07fc6e5763497896b77f8ae0065b1fc2d0aad0aa) by @stonith404)
- keep the labels of job images away from tools on the Docker host such as Traefik ([cdf4497](https://github.com/stonith404/umpteenth/commit/cdf44977a3e4a14d254a72105a917e1ededbaa06) by @stonith404)
- start sandboxes from an image's full name only and keep builds from replacing the images they use ([d414ace](https://github.com/stonith404/umpteenth/commit/d414aceab324fdebbb4617502b6bdd0f6bf96e21) by @stonith404)
- refuse images whose manifest or config takes far more memory than a real one ([bafcc36](https://github.com/stonith404/umpteenth/commit/bafcc36e8ec2663c30d7b761bc99096134b24740) by @stonith404)
- start Kubernetes sandboxes only from images everyone can pull ([28ded06](https://github.com/stonith404/umpteenth/commit/28ded06e3643a9dc091ea5058fb9648c8aef5580) by @stonith404)
- count unfinished image builds per workspace owner instead of per job ([fd36673](https://github.com/stonith404/umpteenth/commit/fd366730e3a00a4d3f51a98b9b36b974b1b15bb5) by @stonith404)
- run no shared BuildKit daemon in the Helm chart while workspaces are on ([56d3add](https://github.com/stonith404/umpteenth/commit/56d3adda78641bd47170786eba87a796ff3d4575) by @stonith404)
- collect a run's artifacts as the agent, so they never hold files only root may read ([b737a55](https://github.com/stonith404/umpteenth/commit/b737a550e81913c64ffe4467b00814bf858e0d10) by @stonith404)
- refuse sandbox images whose links lead root out of the sandbox's own directories on Kubernetes ([cb6b6e1](https://github.com/stonith404/umpteenth/commit/cb6b6e1d0b8f51b3c3bf50cf313193beda81ea40) by @stonith404)
- keep the installation of extra CA certificates away from host folders ([c6cf4b5](https://github.com/stonith404/umpteenth/commit/c6cf4b5cf50d74ad84b27102cb9f8325f96fd6a9) by @stonith404)
- refuse sandbox images that lead a job's folder over the ump CLI on Kubernetes ([730882e](https://github.com/stonith404/umpteenth/commit/730882ecf188ffe8a024fba2696bd05b482b6899) by @stonith404)
- refuse sandbox images whose links lead root into a job's folder on Docker ([8a5fb74](https://github.com/stonith404/umpteenth/commit/8a5fb7446af0c866831a84a16e5df5e4e6feaa66) by @stonith404)
- don't start stdio MCP servers from folders the agent can write to ([40dcab5](https://github.com/stonith404/umpteenth/commit/40dcab591a57941115b08e8d84b20124ad1c2c5a) by @stonith404)
- refuse sandbox images that let the agent replace the ump CLI with Docker too ([f839384](https://github.com/stonith404/umpteenth/commit/f839384fbd9eb057ad2bf87ff666f81f97c38084) by @stonith404)
- bound the memory and connections a sandbox can take on the egress proxy with plain HTTP requests ([9517577](https://github.com/stonith404/umpteenth/commit/9517577237aea514f9eb85757804c53cbc3cd153) by @stonith404)
- bound the time and memory it takes to kill a command whose sandbox keeps talking ([c2c9255](https://github.com/stonith404/umpteenth/commit/c2c92555e5cce58c24c7f2269442f87c8e27d6eb) by @stonith404)
- keep sandboxes off the metadata services of Azure, Google Cloud, Oracle Cloud and Scaleway too ([a82f438](https://github.com/stonith404/umpteenth/commit/a82f43873c4db90eca7c07bf5c6b762527481a24) by @stonith404)
- refuse to start on Kubernetes when sandboxes could reach pods by their public addresses ([f90896a](https://github.com/stonith404/umpteenth/commit/f90896a618ad2b6c80615683d9e412bc0ebc1ef5) by @stonith404)
- leave the Docker host no IPv6 address on run networks, which build steps and root jobs could reach ([bd2788a](https://github.com/stonith404/umpteenth/commit/bd2788a327179c9730d9e56196d4d21b94dc9039) by @stonith404)
- measure the events of a run in bytes before learning from it ([9efefd8](https://github.com/stonith404/umpteenth/commit/9efefd85fda167379dd49af53cdaa0cc4999b554) by @stonith404)
- warn when a run network can't be isolated from the Docker host over IPv6 ([f30a615](https://github.com/stonith404/umpteenth/commit/f30a615988a264de264960d27fd82cc91b2eee9f) by @stonith404)
- refuse requests to an MCP server once its session has ended ([687a985](https://github.com/stonith404/umpteenth/commit/687a985cce008aea0150f60a03594919a250f4af) by @stonith404)

### Documentation

- add a contributor license agreement ([3fec837](https://github.com/stonith404/umpteenth/commit/3fec837a8f965b87011c790ed1191d9d9820146f) by @stonith404)
- fix the security advisory link ([0434c60](https://github.com/stonith404/umpteenth/commit/0434c60be220764505116b70255da712062ee0bf) by @stonith404)
- add a security contact email ([d74283e](https://github.com/stonith404/umpteenth/commit/d74283e440e198544fef8c3084af2226dd19862a) by @stonith404)
- name the gVisor and containerd releases untrusted jobs need ([7537230](https://github.com/stonith404/umpteenth/commit/7537230174b52eb252c1ebeb5c7792302d1e9986) by @stonith404)
- say what removing someone at the sign-in provider leaves running ([0e8e6bc](https://github.com/stonith404/umpteenth/commit/0e8e6bc21308417c97dd9d75f708bee2abfe9223) by @stonith404)
- say when an OAuth login of an MCP server leaves out the resource parameter ([843b3fe](https://github.com/stonith404/umpteenth/commit/843b3fe96036e53eb3ae3b9dea059deaec2fc517) by @stonith404)

### Other

- run the sandbox conformance suite under gVisor on Kubernetes ([dc399ca](https://github.com/stonith404/umpteenth/commit/dc399cad8b9f982ac7007f38a92e3b381cb751e8) by @stonith404)
- add the OSS Scanner build and threat model ([63d592a](https://github.com/stonith404/umpteenth/commit/63d592a6143dacc7af1dac8aca1d46f588a36f5e) by @stonith404)
- show the OSS Scanner the whole repository ([57a398d](https://github.com/stonith404/umpteenth/commit/57a398d98baffd1a4e0700eac825ba8e63ce85fc) by @stonith404)
- name the example secret of the redactor test so the linter doesn't take it for a real one ([9b89a49](https://github.com/stonith404/umpteenth/commit/9b89a4905eeac9cc1a6282db59b70af9cff0a576) by @stonith404)
- hand the image of the build slot test over without a data race ([f02c49d](https://github.com/stonith404/umpteenth/commit/f02c49d7df517c38425b4f24fa43dcb4164e0eca) by @stonith404)
- give the transcript speed test room for the race detector ([fe14f44](https://github.com/stonith404/umpteenth/commit/fe14f44f20401efec1d99f6211c77863cff27f39) by @stonith404)
- stay within the new limit of run events per request ([b868076](https://github.com/stonith404/umpteenth/commit/b868076474ae8edc9d79c76bf0686b4216d1d6a6) by @stonith404)

### Dependencies

- **deps:** bump buildkit ([096d316](https://github.com/stonith404/umpteenth/commit/096d316b5ad0259603756b01dfa65e1dc78ab665) by @stonith404)

**Full Changelog**: https://github.com/stonith404/umpteenth/compare/v0.7.0...v0.8.0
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


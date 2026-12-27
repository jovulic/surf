# Changelog

## [0.3.0](https://github.com/jovulic/surf/compare/v0.2.0...v0.3.0) (2026-12-27)


### Features

* better justfile structure ([5c98b8f](https://github.com/jovulic/surf/commit/5c98b8fafcc79cc72414f9915212373062242994))
* **bws:** setup bws and related chrome browser ([0717bc7](https://github.com/jovulic/surf/commit/0717bc7b54173e78e21b7257134d451f1b636d82))
* **img:** add nix container modules and layered image builder ([e6cd732](https://github.com/jovulic/surf/commit/e6cd732d15a54413408cadf19f873728edc459be))
* **img:** run container services as surf with session dbus and build-time fonts ([4af0768](https://github.com/jovulic/surf/commit/4af07687e385f584788a1f7831788e960ca799bd))
* initial commit ([961c760](https://github.com/jovulic/surf/commit/961c76019a42dfeb32796160ecb13120436ac70f))
* **pxy:** add cockpit ui, durable profiles and session pinning ([57a1130](https://github.com/jovulic/surf/commit/57a11305f0d94bb6ff76707daf8857fce54fc1cf))
* **pxy:** add page view navigation, viewport auto-detach and ui polish ([bd31ba9](https://github.com/jovulic/surf/commit/bd31ba98e171d6eafc396defafbb13eb46b8be28))
* **pxy:** add runtime env overrides, optional config and secret redaction ([39a4634](https://github.com/jovulic/surf/commit/39a4634a229f106ca54ac07d171b1b4c013bbff4))
* **pxy:** complete v1 browser and profile api with browser-level cdp ([a2b0597](https://github.com/jovulic/surf/commit/a2b059714a1e6c9ad58786e6e5d270acd5653df6))
* **pxy:** create browser package ([d04c71f](https://github.com/jovulic/surf/commit/d04c71ff588502780efcc16799af714cd2f35f11))
* **pxy:** create portal package ([3f3b929](https://github.com/jovulic/surf/commit/3f3b9298454ac511b786d52eb822d9db31a9f901))
* **pxy:** create service package ([7097b8f](https://github.com/jovulic/surf/commit/7097b8f45a21796e7445925f52df8c4f73650707))
* **pxy:** finish up pxy app ([ee3ebdd](https://github.com/jovulic/surf/commit/ee3ebdd5640b115045a0ccbe88b30d50e8a6cedb))
* **pxy:** harden browser lifecycle, id validation and cdp endpoint ([ef183d3](https://github.com/jovulic/surf/commit/ef183d3547286d9e3665c63896603dc8a656e717))
* **pxy:** vendor local novnc, add favicon and remove unused cdp stub ([b855b13](https://github.com/jovulic/surf/commit/b855b1365885b71d3a1ec71d53dbea8d658a9a84))
* setup nix flake ([daacc54](https://github.com/jovulic/surf/commit/daacc54a73dcd828165f8db2e54f10f99e1afa0d))
* wire runtime defaults, profiles dir and auth hardening ([3e2ba4d](https://github.com/jovulic/surf/commit/3e2ba4dde6dcc119eb988de9e21efe66f5735188))


### Bug Fixes

* forward shutdown signals in cage and drop -it from just run ([e2f7caf](https://github.com/jovulic/surf/commit/e2f7caf1dc86428e7de334eca0182741c6e7a459))
* **img:** fix machine-id init, pipewire socket wait and log flushing ([101706c](https://github.com/jovulic/surf/commit/101706c0f145147d2bb0b5b18d4b4ecc1fd49965))
* resolve api and session hardening review findings ([5593400](https://github.com/jovulic/surf/commit/55934008d4f73f937032f4a9a77fdfaeab541b1f))
* resolve cit and ci verification review findings ([7b04cbf](https://github.com/jovulic/surf/commit/7b04cbf33347f0e8b41a28e5ab4ddc40906a86ca))
* resolve cockpit ui and e2e verification review findings ([f53b920](https://github.com/jovulic/surf/commit/f53b920793fd658b0d660d760d39242a0d80a7d4))
* resolve graceful container shutdown review findings ([ff684d7](https://github.com/jovulic/surf/commit/ff684d7210dc582f9ccba0890ac557f798ce2b68))
* resolve runtime config and auth review findings ([d021253](https://github.com/jovulic/surf/commit/d0212535e3e1b756de3068f199f4bd0abd3dd3a9))


### Documentation

* add project docs and agents ([cd0ceda](https://github.com/jovulic/surf/commit/cd0ceda1cd4785338fee9a8e02b4e6dbfe8e7907))
* clear resolved container cleanup items from decisions ([9604f5f](https://github.com/jovulic/surf/commit/9604f5f332456682904eec7a0d3c173813047792))
* document graceful cage shutdown and cit shutdown checks ([7da3974](https://github.com/jovulic/surf/commit/7da39747388fb0c87dbd4cb841a1fabd3d299926))
* document SURF_CONFIG, log redaction and clear D-0009 items ([da1254e](https://github.com/jovulic/surf/commit/da1254ec2f08f1e94e3732d5b715f286d9dfe30c))
* migrate project documents, alloy model and repo guides ([98ae7c6](https://github.com/jovulic/surf/commit/98ae7c695b54ca99387a27f0e3986b3a48e872c5))
* rename deferred to deferrals with four-digit ids ([ac694ed](https://github.com/jovulic/surf/commit/ac694ed717e0f27675d7feea094c31a835219218))
* resolve container runtime review findings ([03848ad](https://github.com/jovulic/surf/commit/03848adc8fd8d4b7da2c22914478dee01824f6b0))
* settle cockpit, api and default execution mode decisions ([a0bb914](https://github.com/jovulic/surf/commit/a0bb9147198892313e3bb9afb8e0a785f9b0d89c))
* update cockpit, api, auth, tooling docs and clear D-0011 and D-0013 ([b512480](https://github.com/jovulic/surf/commit/b5124808776fb5e9a82e6f53bd87d4d3b71c785c))
* update sessions model, api docs and clear D-0012, D-0014 and D-0015 ([f335b80](https://github.com/jovulic/surf/commit/f335b8005b7a2f2238e2f263b6144ae8e17b54ed))
* update source, delivery, D-0016 and clear D-0017 code to change ([3ae22e4](https://github.com/jovulic/surf/commit/3ae22e482d061a50e502a06d40efd10474ea953a))
* update to agents and architecture ([5daefc6](https://github.com/jovulic/surf/commit/5daefc61de6cdf40f3510972857e697d27668175))


### Tests

* add podman container integration test harness ([1e9a597](https://github.com/jovulic/surf/commit/1e9a59700c2cd2211390f69a429edfcade67b3b3))
* drop port 9222 from cit and verify container runtime ([d03c120](https://github.com/jovulic/surf/commit/d03c120f1a91871343636dc953e29ce924813cd0))
* expand podman cit for runtime, auth, novnc and proxy checks ([71d1fff](https://github.com/jovulic/surf/commit/71d1fff55b23ede62284130ca3fb80d69b155d49))
* **pxy:** move portal javascript tests under tests/portal ([44a5004](https://github.com/jovulic/surf/commit/44a50046371c83681e8d064ef1daa17c87735178))


### Development Changes

* add actionlint and github actions ci check workflow ([3849007](https://github.com/jovulic/surf/commit/384900701ae9cb4cd507f80f1a5225e4b4055e05))
* add release-please workflow and version manifest ([25597d4](https://github.com/jovulic/surf/commit/25597d47d6339d9cab3bd834b738b88e82e76df0))
* configure dev shell, justfile and openspec ([ec294af](https://github.com/jovulic/surf/commit/ec294af8a57abba44874b37bedccd56bd70edb4f))
* fix pxy vendor hash, target x86_64-linux and clean tooling ([3c364fc](https://github.com/jovulic/surf/commit/3c364fc25055b1231ce0576fc110bb33a4ea823f))
* grant contents read to release publish job ([9b80677](https://github.com/jovulic/surf/commit/9b806770b176e1719513f289c568b4eedd84a9dc))


### General Changes

* simplify ephemeral selector ([ab77cc0](https://github.com/jovulic/surf/commit/ab77cc0bcc59517c3634eec3ac5cb17a5583be5a))

## [0.2.0](https://github.com/jovulic/surf/compare/v0.1.0...v0.2.0) (2026-12-27)


### Features

* better justfile structure ([5c98b8f](https://github.com/jovulic/surf/commit/5c98b8fafcc79cc72414f9915212373062242994))
* **bws:** setup bws and related chrome browser ([0717bc7](https://github.com/jovulic/surf/commit/0717bc7b54173e78e21b7257134d451f1b636d82))
* **img:** add nix container modules and layered image builder ([e6cd732](https://github.com/jovulic/surf/commit/e6cd732d15a54413408cadf19f873728edc459be))
* **img:** run container services as surf with session dbus and build-time fonts ([4af0768](https://github.com/jovulic/surf/commit/4af07687e385f584788a1f7831788e960ca799bd))
* initial commit ([961c760](https://github.com/jovulic/surf/commit/961c76019a42dfeb32796160ecb13120436ac70f))
* **pxy:** add cockpit ui, durable profiles and session pinning ([57a1130](https://github.com/jovulic/surf/commit/57a11305f0d94bb6ff76707daf8857fce54fc1cf))
* **pxy:** add page view navigation, viewport auto-detach and ui polish ([bd31ba9](https://github.com/jovulic/surf/commit/bd31ba98e171d6eafc396defafbb13eb46b8be28))
* **pxy:** add runtime env overrides, optional config and secret redaction ([39a4634](https://github.com/jovulic/surf/commit/39a4634a229f106ca54ac07d171b1b4c013bbff4))
* **pxy:** complete v1 browser and profile api with browser-level cdp ([a2b0597](https://github.com/jovulic/surf/commit/a2b059714a1e6c9ad58786e6e5d270acd5653df6))
* **pxy:** create browser package ([d04c71f](https://github.com/jovulic/surf/commit/d04c71ff588502780efcc16799af714cd2f35f11))
* **pxy:** create portal package ([3f3b929](https://github.com/jovulic/surf/commit/3f3b9298454ac511b786d52eb822d9db31a9f901))
* **pxy:** create service package ([7097b8f](https://github.com/jovulic/surf/commit/7097b8f45a21796e7445925f52df8c4f73650707))
* **pxy:** finish up pxy app ([ee3ebdd](https://github.com/jovulic/surf/commit/ee3ebdd5640b115045a0ccbe88b30d50e8a6cedb))
* **pxy:** harden browser lifecycle, id validation and cdp endpoint ([ef183d3](https://github.com/jovulic/surf/commit/ef183d3547286d9e3665c63896603dc8a656e717))
* **pxy:** vendor local novnc, add favicon and remove unused cdp stub ([b855b13](https://github.com/jovulic/surf/commit/b855b1365885b71d3a1ec71d53dbea8d658a9a84))
* setup nix flake ([daacc54](https://github.com/jovulic/surf/commit/daacc54a73dcd828165f8db2e54f10f99e1afa0d))
* wire runtime defaults, profiles dir and auth hardening ([3e2ba4d](https://github.com/jovulic/surf/commit/3e2ba4dde6dcc119eb988de9e21efe66f5735188))


### Bug Fixes

* forward shutdown signals in cage and drop -it from just run ([e2f7caf](https://github.com/jovulic/surf/commit/e2f7caf1dc86428e7de334eca0182741c6e7a459))
* **img:** fix machine-id init, pipewire socket wait and log flushing ([101706c](https://github.com/jovulic/surf/commit/101706c0f145147d2bb0b5b18d4b4ecc1fd49965))
* resolve api and session hardening review findings ([5593400](https://github.com/jovulic/surf/commit/55934008d4f73f937032f4a9a77fdfaeab541b1f))
* resolve cit and ci verification review findings ([7b04cbf](https://github.com/jovulic/surf/commit/7b04cbf33347f0e8b41a28e5ab4ddc40906a86ca))
* resolve cockpit ui and e2e verification review findings ([f53b920](https://github.com/jovulic/surf/commit/f53b920793fd658b0d660d760d39242a0d80a7d4))
* resolve graceful container shutdown review findings ([ff684d7](https://github.com/jovulic/surf/commit/ff684d7210dc582f9ccba0890ac557f798ce2b68))
* resolve runtime config and auth review findings ([d021253](https://github.com/jovulic/surf/commit/d0212535e3e1b756de3068f199f4bd0abd3dd3a9))


### Documentation

* add project docs and agents ([cd0ceda](https://github.com/jovulic/surf/commit/cd0ceda1cd4785338fee9a8e02b4e6dbfe8e7907))
* clear resolved container cleanup items from decisions ([9604f5f](https://github.com/jovulic/surf/commit/9604f5f332456682904eec7a0d3c173813047792))
* document graceful cage shutdown and cit shutdown checks ([7da3974](https://github.com/jovulic/surf/commit/7da39747388fb0c87dbd4cb841a1fabd3d299926))
* document SURF_CONFIG, log redaction and clear D-0009 items ([da1254e](https://github.com/jovulic/surf/commit/da1254ec2f08f1e94e3732d5b715f286d9dfe30c))
* migrate project documents, alloy model and repo guides ([98ae7c6](https://github.com/jovulic/surf/commit/98ae7c695b54ca99387a27f0e3986b3a48e872c5))
* rename deferred to deferrals with four-digit ids ([ac694ed](https://github.com/jovulic/surf/commit/ac694ed717e0f27675d7feea094c31a835219218))
* resolve container runtime review findings ([03848ad](https://github.com/jovulic/surf/commit/03848adc8fd8d4b7da2c22914478dee01824f6b0))
* settle cockpit, api and default execution mode decisions ([a0bb914](https://github.com/jovulic/surf/commit/a0bb9147198892313e3bb9afb8e0a785f9b0d89c))
* update cockpit, api, auth, tooling docs and clear D-0011 and D-0013 ([b512480](https://github.com/jovulic/surf/commit/b5124808776fb5e9a82e6f53bd87d4d3b71c785c))
* update sessions model, api docs and clear D-0012, D-0014 and D-0015 ([f335b80](https://github.com/jovulic/surf/commit/f335b8005b7a2f2238e2f263b6144ae8e17b54ed))
* update source, delivery, D-0016 and clear D-0017 code to change ([3ae22e4](https://github.com/jovulic/surf/commit/3ae22e482d061a50e502a06d40efd10474ea953a))
* update to agents and architecture ([5daefc6](https://github.com/jovulic/surf/commit/5daefc61de6cdf40f3510972857e697d27668175))


### Tests

* add podman container integration test harness ([1e9a597](https://github.com/jovulic/surf/commit/1e9a59700c2cd2211390f69a429edfcade67b3b3))
* drop port 9222 from cit and verify container runtime ([d03c120](https://github.com/jovulic/surf/commit/d03c120f1a91871343636dc953e29ce924813cd0))
* expand podman cit for runtime, auth, novnc and proxy checks ([71d1fff](https://github.com/jovulic/surf/commit/71d1fff55b23ede62284130ca3fb80d69b155d49))
* **pxy:** move portal javascript tests under tests/portal ([44a5004](https://github.com/jovulic/surf/commit/44a50046371c83681e8d064ef1daa17c87735178))


### Development Changes

* add actionlint and github actions ci check workflow ([3849007](https://github.com/jovulic/surf/commit/384900701ae9cb4cd507f80f1a5225e4b4055e05))
* add release-please workflow and version manifest ([25597d4](https://github.com/jovulic/surf/commit/25597d47d6339d9cab3bd834b738b88e82e76df0))
* configure dev shell, justfile and openspec ([ec294af](https://github.com/jovulic/surf/commit/ec294af8a57abba44874b37bedccd56bd70edb4f))
* fix pxy vendor hash, target x86_64-linux and clean tooling ([3c364fc](https://github.com/jovulic/surf/commit/3c364fc25055b1231ce0576fc110bb33a4ea823f))
* grant contents read to release publish job ([9b80677](https://github.com/jovulic/surf/commit/9b806770b176e1719513f289c568b4eedd84a9dc))


### General Changes

* simplify ephemeral selector ([ab77cc0](https://github.com/jovulic/surf/commit/ab77cc0bcc59517c3634eec3ac5cb17a5583be5a))

## Changelog

# Changelog

## [1.11.0](https://github.com/Maroon-Rides/api/compare/v1.10.0...v1.11.0) (2027-01-02)


### Features

* drop the legacy websocket and require app 3.2.0 ([#36](https://github.com/Maroon-Rides/api/issues/36)) ([f9a94b5](https://github.com/Maroon-Rides/api/commit/f9a94b579eabcd24975fb251a457c5bb84e53084))


### Bug Fixes

* **deps:** update ant to v0.19.0 and migrate on one connection pool ([#37](https://github.com/Maroon-Rides/api/issues/37)) ([42b05f5](https://github.com/Maroon-Rides/api/commit/42b05f51d58b91d8008cf36b393efa76b7dc8822))

## [1.10.0](https://github.com/Maroon-Rides/api/compare/v1.9.4...v1.10.0) (2026-12-25)


### Features

* run the gateway and the requester on gusset ([#29](https://github.com/Maroon-Rides/api/issues/29)) ([34fbc91](https://github.com/Maroon-Rides/api/commit/34fbc918552b2e324fe70aa1e922ffe4b772ec2d))
* send live data over Socket.IO ([#35](https://github.com/Maroon-Rides/api/issues/35)) ([92a3bbb](https://github.com/Maroon-Rides/api/commit/92a3bbb7466fa711c5e9cf437d9c2e893433a361))


### Code Refactoring

* move the database layer from bun to ant ([#32](https://github.com/Maroon-Rides/api/issues/32)) ([6a830c9](https://github.com/Maroon-Rides/api/commit/6a830c95d30fce6176d8d2dc66e9ca9d01b60f17))

## [1.9.4](https://github.com/Maroon-Rides/api/compare/v1.9.3...v1.9.4) (2026-12-23)


### Bug Fixes

* **live-data:** refetch departures only when they are older than 45 seconds ([#26](https://github.com/Maroon-Rides/api/issues/26)) ([7d3418c](https://github.com/Maroon-Rides/api/commit/7d3418c7739b5876f19cc2bc39ae15de54b71aa6))

## [1.9.3](https://github.com/Maroon-Rides/api/compare/v1.9.2...v1.9.3) (2026-12-23)


### Bug Fixes

* **live-data:** keep a route's live data for 30 seconds after its last client leaves ([#20](https://github.com/Maroon-Rides/api/issues/20)) ([c317241](https://github.com/Maroon-Rides/api/commit/c317241535c3432f9f9667125e32a7150920ccb6))
* **requester:** skip stop amenity writes that change nothing ([#19](https://github.com/Maroon-Rides/api/issues/19)) ([6cd822c](https://github.com/Maroon-Rides/api/commit/6cd822c1d3d72b8efff50ae12261cceaaec583b4))
* **requester:** write only the rows that changed in each sync ([#21](https://github.com/Maroon-Rides/api/issues/21)) ([bdcd222](https://github.com/Maroon-Rides/api/commit/bdcd222a50c5f4781839c3b269f7712cbdd0cd50))
* **sync:** stop losing changes that commit after a newer one was synced ([#25](https://github.com/Maroon-Rides/api/issues/25)) ([ef9d8e2](https://github.com/Maroon-Rides/api/commit/ef9d8e26996460ee66056ecba985ecceb10475d1))
* **sync:** stop sending deletes for past timetables ([#23](https://github.com/Maroon-Rides/api/issues/23)) ([6aadc0b](https://github.com/Maroon-Rides/api/commit/6aadc0b7f7f4f81d60c40f263c1b16ffed2215ac))

## [1.9.2](https://github.com/Maroon-Rides/api/compare/v1.9.1...v1.9.2) (2026-12-09)


### Bug Fixes

* **busapi:** move off a broken upstream backend with a new session ([#17](https://github.com/Maroon-Rides/api/issues/17)) ([9aafe70](https://github.com/Maroon-Rides/api/commit/9aafe70e5381c09b65e1cdad2ca088c747139049))

## [1.9.1](https://github.com/Maroon-Rides/api/compare/v1.9.0...v1.9.1) (2026-11-14)


### Bug Fixes

* **sync:** stop resending tombstones that predate a full sync ([#15](https://github.com/Maroon-Rides/api/issues/15)) ([088cd01](https://github.com/Maroon-Rides/api/commit/088cd0101bbf0c0dd29f4ed7489f32ff9749a91b))

## [1.9.0](https://github.com/Maroon-Rides/api/compare/v1.8.0...v1.9.0) (2026-11-14)


### Features

* identify app sessions by X-App-Platform and X-App-Version headers ([#12](https://github.com/Maroon-Rides/api/issues/12)) ([2e7520e](https://github.com/Maroon-Rides/api/commit/2e7520efea478e6b35377899850e39f77ac015c0))
* **sync:** add RoutesV2 with isLoop and order gameday directions pregame first ([#13](https://github.com/Maroon-Rides/api/issues/13)) ([2016660](https://github.com/Maroon-Rides/api/commit/2016660a4a5cb17662c2d6afc6603c2cca88fab0))

## [1.8.0](https://github.com/Maroon-Rides/api/compare/v1.7.0...v1.8.0) (2026-10-23)


### Features

* add healthz endpoint excluded from request metrics ([9757552](https://github.com/Maroon-Rides/api/commit/97575523e96c9dcb0109dc67ff0d3c9b219ec7a4))

## [1.7.0](https://github.com/Maroon-Rides/api/compare/v1.6.0...v1.7.0) (2026-10-22)


### Features

* track app sessions by platform and version ([6b7817a](https://github.com/Maroon-Rides/api/commit/6b7817a547f086c736da523bb755fb5f2a3869f0))

## [1.6.0](https://github.com/Maroon-Rides/api/compare/v1.5.0...v1.6.0) (2026-10-22)


### Features

* client report endpoint with sync failure events and metrics ([35daf33](https://github.com/Maroon-Rides/api/commit/35daf33a6aca4beddd89fa17f7c52be93f4c1767))


### Bug Fixes

* hide raw error fields from gateway error responses ([68d5980](https://github.com/Maroon-Rides/api/commit/68d5980e5276e41c70104d42da3cc3b5c989453a))

## [1.5.0](https://github.com/Maroon-Rides/api/compare/v1.4.0...v1.5.0) (2026-10-19)


### Features

* route planning API ([aa0da41](https://github.com/Maroon-Rides/api/commit/aa0da419b919d2bb68bd1d6ed8355a7d86a14f27))

## [1.4.0](https://github.com/Maroon-Rides/api/compare/v1.3.0...v1.4.0) (2026-10-16)


### Features

* per-route websocket subscription metrics ([877775b](https://github.com/Maroon-Rides/api/commit/877775bd8d7056a05622112f0e0cc83cc4d020ef))

## [1.3.0](https://github.com/Maroon-Rides/api/compare/v1.2.2...v1.3.0) (2026-10-16)


### Features

* prometheus metrics ([fbf43f5](https://github.com/Maroon-Rides/api/commit/fbf43f5040948347bd4148618e24134008bf092a))
* retry requester jobs and count exhausted retries ([13136a7](https://github.com/Maroon-Rides/api/commit/13136a7cbb00c1cab3872764fb2c02a0a18cfe03))
* sync checkpoint age metrics ([ada63bd](https://github.com/Maroon-Rides/api/commit/ada63bdeeba1cf3eadb011533ed16f887dafbd99))

## [1.2.2](https://github.com/Maroon-Rides/api/compare/v1.2.1...v1.2.2) (2026-10-05)


### Bug Fixes

* drop directions missing from base data ([9c75891](https://github.com/Maroon-Rides/api/commit/9c75891b1c6e08a5272ee756501ef24cb593b8e7))

## [1.2.1](https://github.com/Maroon-Rides/api/compare/v1.2.0...v1.2.1) (2026-10-02)


### Bug Fixes

* unique stops per direction ([6f97ea2](https://github.com/Maroon-Rides/api/commit/6f97ea233376494a22235fb7adb6442767fa14a0))

## [1.2.0](https://github.com/Maroon-Rides/api/compare/v1.1.0...v1.2.0) (2026-10-01)


### Features

* log failed job runs from the scheduler ([c43140c](https://github.com/Maroon-Rides/api/commit/c43140cc2d079d83e36d7b17d4e1e9bd06dda1e4))


### Bug Fixes

* skip tls verification for the gtfs feed ([aa254c7](https://github.com/Maroon-Rides/api/commit/aa254c7c349108cff99e9db9751deb059d743343))

## [1.1.0](https://github.com/Maroon-Rides/api/compare/v1.0.0...v1.1.0) (2026-10-01)


### Features

* default direction stop timepoints to false and keep them across route syncs ([a85194f](https://github.com/Maroon-Rides/api/commit/a85194f782b672eac2d3ef1be85c5e8dd0e85249))
* sync stop timepoints hourly from the tamu gtfs feed ([008ffd3](https://github.com/Maroon-Rides/api/commit/008ffd373a516eafe4ee5dcf6a531bb1b5960a49))


### Bug Fixes

* start job scheduler after migrations apply ([10ba24e](https://github.com/Maroon-Rides/api/commit/10ba24ee95c9de83a027b0e22627f01113c2f6c0))

## 1.0.0 (2026-10-01)


### Features

* ci ([fdad42b](https://github.com/Maroon-Rides/api/commit/fdad42bd5b96c81f82eb3b3beeb9ad67689f185a))
* cors ([afc832c](https://github.com/Maroon-Rides/api/commit/afc832c5b9631f90bc42d8f7ab5344b28dc114ec))
* initial commit ([b3caf6b](https://github.com/Maroon-Rides/api/commit/b3caf6b039d2be0717db4ec2dac70a33151023ad))
* sync api completion, websocket evets, and load testing ([d0561b9](https://github.com/Maroon-Rides/api/commit/d0561b9afd776937ec6cc24b56fbdcd059e5768c))
* testing and per commit builds ([a425dd7](https://github.com/Maroon-Rides/api/commit/a425dd7148923fe7a26b6e4a9aa34bc155bf5d76))

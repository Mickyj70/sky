# Third-party notices

Sky's MIT license applies to Sky code. Dependencies retain their own licenses; it does not relicense upstream libraries or provider data.

The SQLite driver introduced by issue #6 is [modernc.org/sqlite v1.46.1](https://pkg.go.dev/modernc.org/sqlite@v1.46.1), under the following BSD-style license. Packaged releases must also retain applicable notices for transitive dependencies and other components; this file is not a complete dependency license inventory.

```text
Copyright (c) 2017 The Sqlite Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this
list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright notice,
this list of conditions and the following disclaimer in the documentation
and/or other materials provided with the distribution.

3. Neither the name of the copyright holder nor the names of its contributors
may be used to endorse or promote products derived from this software without
specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

```

## Nigerian state boundaries

`internal/cli/geodata/nigeria-adm1.json` derives from GRID3 Nigeria ADM1 boundaries
distributed by geoBoundaries under CC BY 4.0. Sky uses the simplified snapshot,
rounds coordinates to five decimal places, and renames the FCT display label.

- [Source and license metadata](https://www.geoboundaries.org/api/current/gbOpen/NGA/ADM1/)
- [Pinned simplified geometry](https://www.geoboundaries.org/data/snapshots/1c423398df24ddf6e730b116567d2181c9782778d0459c3f3b76ca2f9f12b6bc/gbOpen/NGA/ADM1/geoBoundaries-NGA-ADM1_simplified.geojson)
- [CC BY 4.0 license](https://creativecommons.org/licenses/by/4.0/)

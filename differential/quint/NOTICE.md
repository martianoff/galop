# Third-party notice

`Quint.g4` and the specifications under `specs/` are copies of files of
[informalsystems/quint](https://github.com/informalsystems/quint), at `main`
`6cd3bec2`: `quint/src/generated/Quint.g4`, and every `.qnt` file of the
repository under `specs/` with its path there. They are kept verbatim. They
are test data: galop's own code does not include them.

`//differential/quint:quint_plain` derives `plain/Quint.g4` from `Quint.g4` at
build time with `strip_code.mjs`. It removes the grammar's code and nothing
else: the `@header` action (an import of Quint's `quintError` module), the
embedded actions in `wrongTypeApplication`, `expr`'s `errorEq` alternative,
`simpleId` and `identifier` (each reports an error with
`notifyErrorListeners`), `simpleId`'s parameter `[context: string]` and the
arguments its callers pass it. The rules, alternatives, labels and lexer
rules are `Quint.g4`'s.

`quintError.js` and `quintError.d.ts` are galop's, not copies: a stand-in
for the `quintError` module the `@header` imports, for the tests that run
the grammar's code.

Apache License, Version 2.0 (its full text is galop's
[LICENSE](../../LICENSE)). Quint's repository has no NOTICE file; its LICENSE
ends with these lines, and the grammar's header comment names its authors
(Igor Konnov, Shon Feder, Gabriela Moreira, Jure Kukovec, Thomas Pani;
Informal Systems, 2021-2025):

```
This software has been developed by the following core contributors:

  * Igor Konnov: Informal Systems (Austria) 2021-2023.
  * Shon Feder: Informal Systems (Canada), 2021-2023.
  * Gabriela Moreira: Informal Systems (Brazil), 2021-2023.
  * Jure Kukovec: Informal Systems (Austria) 2021-2023.
  * Thomas Pani: Informal Systems (Austria), 2022-2023.

Further, we appreciate minor code and documentation contributions by:

  * @achamayou Amaury Chamayou, 2023.
  * @bu6n Billy: 2023.
  * @cason Daniel: 2023.
  * @hosamsayahi Hosam Sayahi, 2023.
  * @ivan-gavran Ivan Gavran: Informal Systems (Austria), 2023.
  * @josef-widder Josef Widder: Informal Systems (Austria), 2023.
  * @lasarojc Lasaro: Informal Systems, 2022.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
```

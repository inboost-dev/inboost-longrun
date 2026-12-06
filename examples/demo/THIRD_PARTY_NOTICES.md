# Third-Party Notices (`examples/demo/`)

The demo scripts and self-contained fixtures created by InBoost Technologies under `examples/demo/` are licensed under the MIT License (`examples/demo/LICENSE`).

`examples/demo/run_sample.sh` additionally embeds the following Django regression test patch for reproducible evaluation against SWE-bench Verified instance `django__django-15128` (Django Trac Ticket `#33319`):

---

## 1. Django Test Patch (`tests/queries/models.py`, `tests/queries/tests.py`)

- **Source:** Django (`https://github.com/django/django`), base commit `cb383753c0e0eb52306e1024d32a782549c27e61`, Django Trac Ticket `#33319` (`https://code.djangoproject.com/ticket/33319`) / `django__django-15128`
- **License:** BSD-3-Clause License

```text
Copyright (c) Django Software Foundation and individual contributors.
All rights reserved.

Redistribution and use in source and binary forms, with or without modification,
are permitted provided that the following conditions are met:

    1. Redistributions of source code must retain the above copyright notice,
       this list of conditions and the following disclaimer.

    2. Redistributions in binary form must reproduce the above copyright
       notice, this list of conditions and the following disclaimer in the
       documentation and/or other materials provided with the distribution.

    3. Neither the name of Django nor the names of its contributors may be used
       to endorse or promote products derived from this software without
       specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

---

## 2. Task Summary & Benchmark Identifier (`django__django-15128`)

- **Task Summary:** The prompt summary embedded in `examples/demo/run_sample.sh` is independently written by InBoost Technologies under the MIT License (`examples/demo/LICENSE`).
- **Reference:** Public SWE-bench Verified instance `django__django-15128` (`https://github.com/princeton-nlp/SWE-bench`), corresponding to upstream Django Trac Ticket `#33319` (`https://code.djangoproject.com/ticket/33319`).

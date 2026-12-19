# Third-party notices

Guru IT Vision uses the open-source components below. Their licences are their own; none of them
is changed by the Guru IT Vision licence (see `LICENSE`). Guru IT Vision does **not** include
these components in its own download, except the Go standard library, which is compiled into the
`giv` program. The installer downloads the others from their publishers when you install, and
puts each one in the Guru IT Vision folder (the Windows installer can also carry them inside an
offline package; see "FFmpeg" below).

| Component | What it does here | Licence | Where it comes from |
|---|---|---|---|
| Go standard library | the `giv` server program | BSD-3-Clause (text below) | compiled into `giv` |
| go2rtc | receives camera streams and serves live video | MIT | github.com/AlexxIT/go2rtc |
| FFmpeg | records video; reads key frames for AI | GPL-3.0 (Windows build); GPL (Linux, the version depends on how the distribution built it) | Windows: gyan.dev "release essentials" build. Linux: the operating system's `ffmpeg` package |
| Node.js | runs the AI helper (`ai/helper.js`) | MIT (the download also contains parts under other licences, listed in its own LICENSE file) | nodejs.org, checked by SHA-256 |
| ONNX Runtime (`onnxruntime-node`) | runs the AI models | MIT | npm, version pinned in the installer |
| YOLOX models (nano, tiny, s, m) | find people, vehicles and animals | Apache-2.0 | github.com/Megvii-BaseDetection/YOLOX, release 0.1.1rc0, checked by SHA-256 |
| WinSW (Windows only) | runs the server as a Windows service | MIT | github.com/winsw/winsw, version 2.12.0 |
| Caddy (only if you turn on HTTPS) | HTTPS front door | Apache-2.0 | github.com/caddyserver/caddy |

The exact licence text of every downloaded component is in the archive it comes in. Each
publisher's repository is the authority for its licence.

## FFmpeg

FFmpeg is used as a separate program that Guru IT Vision starts; it is not linked into Guru IT
Vision. The Windows build downloaded by the installer is licensed under the GNU General Public
License version 3, and the complete source code for it is available from the publisher at
https://www.gyan.dev/ffmpeg/builds/ and from https://ffmpeg.org/ . If you receive FFmpeg inside an
offline Guru IT Vision package, Guru IT will give you, on request, the corresponding source code
or a link to it for at least three years after you received it. The GPL gives you the right to
copy, change and pass on that program under the same licence.

## YOLOX models and the COCO dataset

The detection models are the pretrained YOLOX weights published by Megvii under the Apache
License 2.0. They were trained on the COCO dataset (https://cocodataset.org); the dataset's
annotations are published under CC BY 4.0, and the models contain no images from it.
"Detections" are estimates and can be wrong.

## Trademarks

Hikvision, Dahua, Uniview, Reolink, TP-Link, Axis, ONVIF and other names are trademarks of their
owners. They appear only to say which cameras work with the software. Guru IT is not affiliated
with, or endorsed by, any of them.

## Go standard library (BSD-3-Clause)

Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

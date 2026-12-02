MySpotify 里编进程序的第三方代码按各自的许可证分发，原文都在这个文件夹里。
MySpotify 自己的许可证（AGPL-3.0）是上一层的 LICENSE。

Go 标准库                         go1.27.3     go-LICENSE、go-PATENTS
github.com/coder/websocket        v1.8.15      github.com_coder_websocket-LICENSE.txt
github.com/ebitengine/purego      v0.11.1      github.com_ebitengine_purego-LICENSE
github.com/egoist/mygo            v0.11.1      github.com_egoist_mygo-LICENSE
  其中 internal/shader、internal/shaderir 来自 Ebitengine 的 Kage 编译器
                                               github.com_egoist_mygo_internal_shader-LICENSE（Apache-2.0）
github.com/go-text/typesetting    v0.3.5       github.com_go-text_typesetting-LICENSE
golang.org/x/image                v0.46.0      golang.org_x_image-LICENSE、-PATENTS
golang.org/x/net                  v0.59.0      golang.org_x_net-LICENSE、-PATENTS（只在 Windows 版里）
golang.org/x/sys                  v0.49.0      golang.org_x_sys-LICENSE、-PATENTS（只在 Windows 版里）
golang.org/x/text                 v0.43.0      golang.org_x_text-LICENSE、-PATENTS
hls.js                            internal/player/web/hls.min.js   hls.js-LICENSE（Apache-2.0）
OpenCC 繁简字表                   internal/lyrics/TSCharacters.txt OpenCC-LICENSE（Apache-2.0）
OpenCC 简繁词表                   internal/lyrics/STPhrases.txt    OpenCC-LICENSE（Apache-2.0）
OpenCC 简繁字表                   internal/lyrics/STCharacters.txt OpenCC-LICENSE（Apache-2.0）
OpenCC 台湾异体字表               internal/lyrics/TWVariants.txt   OpenCC-LICENSE（Apache-2.0）

go.mod 里的模块有变动时，这里要跟着改。

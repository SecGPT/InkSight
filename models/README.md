# models — 离线模型目录

PP-OCR v4/v5/v6 的 ONNX 模型、方向分类模型、识别字典与整图分析模型（PULC）。**模型文件不入 git**，由脚本下载到本目录（PP-OCR 走 HuggingFace hf-mirror 镜像，整图分析走 jsdelivr CDN）。

## 目录结构（下载后）

```
models/
├── v4/            det.onnx · rec.onnx · dict.txt
├── v5/            det.onnx · rec.onnx · dict.txt
├── v6/            det.onnx · rec.onnx（规格: tiny/small/medium，OCR_V6_TIER 控制）
└── common/        cls.onnx（行方向分类，v4/v6 共用）
                    orient.onnx · orient_labels.txt（整图方向 0/90/180/270，PULC）
                    quality.onnx · quality_labels.txt（清晰度 clear/blur，PULC）
```

## 下载

```bash
bash models/download_models.sh              # 全部（默认）：v4+v5+v6+整图分析
bash models/download_models.sh v6           # 仅 v6
bash models/download_models.sh insight      # 仅整图分析（orient/quality）
OCR_V6_TIER=small bash models/download_models.sh v6   # v6 规格 tiny(默认)/small/medium
```

Windows 在 Git Bash 中执行同一命令。任一版本就绪即可启动；缺失时引擎自动 Mock 降级。整图分析模型缺失时对应功能自动关闭（识别不受影响）。onnxruntime 运行库由 `libs/download_libs.sh` 自行下载（见 `libs/README.md`）。

**许可随行**：各模型目录随下载放置上游 LICENSE 原文（均为 Apache-2.0：v4=RapidOCR，v5/v6/common=PaddleOCR / PaddleClas）——模型经脚本分发即构成再分发，许可原文须就地保留（获取失败不阻塞模型下载，台账见下表）。

## 下载地址

| 版本 | 源 |
|------|------|
| v4 | `SWHL/RapidOCR`（PP-OCRv4 det/rec ONNX，hf-mirror 镜像） |
| v5 | `bukuroo/PPOCRv5-ONNX`（det/rec/cls/dict，hf-mirror 镜像） |
| v6 | `PaddlePaddle/PP-OCRv6_<规格>_det_onnx` / `PP-OCRv6_<规格>_rec_onnx`（官方仓库，hf-mirror 镜像） |
| 整图分析 | `lets-mica/mica-ai` `model-tools/classify/models/`（jsdelivr CDN，raw 源作回退） |

onnxruntime 运行库（GitHub `microsoft/onnxruntime` releases v1.28.2）下载地址见 `libs/download_libs.sh`（唯一权威）。

完整地址清单以 `download_models.sh` 为准（唯一权威）。

## 模型 License 台账

借鉴 mica-ai（Apache-2.0）的模型准入纪律：**新增 / 替换任何模型前先过商用自检清单**——
License 是否允许商用与再分发？是否需要保留署名（NOTICE/本表）？二级许可文件是否随模型分发？
仅接受 Apache-2.0 / MIT / BSD / ISC / MulanPSL-2.0 等同等宽松协议；`NC`（NonCommercial）类一律禁止。

| 模型 | 上游 / 转换 | License | 商用 |
|------|------------|---------|------|
| v4 det/rec（ch_PP-OCRv4_*_infer） | PaddleOCR → RapidOCR ONNX | Apache-2.0 | ✅ |
| v5 det/rec/cls（ppocrv5-mobile-*） | PaddleOCR → bukuroo ONNX | Apache-2.0 | ✅ |
| v6 det/rec（PP-OCRv6_<规格>） | PaddlePaddle 官方 ONNX 导出 | Apache-2.0 | ✅ |
| common/cls.onnx（行方向分类） | PaddleOCR（随 v5 下载，v4/v6 共用） | Apache-2.0 | ✅ |
| common/orient.onnx（整图方向，PULC text_image_orientation） | PaddleClas → mica-ai paddle2onnx | Apache-2.0 | ✅ |
| common/quality.onnx（清晰度，PULC clarity_assessment） | PaddleClas → mica-ai paddle2onnx | Apache-2.0 | ✅ |
| 识别字典（ppocr_keys_v1 / ppocrv5_dict / v6 内嵌提取） | PaddleOCR | Apache-2.0 | ✅ |

onnxruntime 运行库 License（MIT）见 `libs/README.md`。

## 模型转换（自备模型时）

官方 PaddleOCR 推理模型转 ONNX 使用 [paddle2onnx](https://github.com/PaddlePaddle/Paddle2ONNX)：
`paddle2onnx --model_dir <dir> --model_filename inference.pdmodel --params_filename inference.pdiparams --save_file det.onnx`
转换后的 det/rec/dict 按上表目录放置即可被引擎识别（文件名约定见脚本）。

**同族模型换装约定**：契约一致（输入名/形状、输出个数与语义、归一化方式）的同族模型只需替换文件或改 `ocr.image_analysis.*_model` 路径配置，不改代码；契约有差异时先把差异显式化为配置项再切换。类别语义一律以随模型分发的 `*_labels.txt`（行序即类别索引）为准，禁止凭输出维度猜测。

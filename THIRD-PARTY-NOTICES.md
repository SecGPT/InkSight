# Third-Party Notices — 第三方组件与模型声明

本项目（会意 InkSight）代码采用 [MIT License](LICENSE)。
以下第三方组件与模型**不随本仓库分发**，由 `models/download_models.sh` 与 `libs/download_libs.sh`
在使用侧下载；使用本项目即代表同意按各组件自身许可使用它们。逐项许可与来源如下。

## 运行库与工具

| 组件 | 用途 | 许可 | 来源 |
|------|------|------|------|
| ONNX Runtime（C++ 运行库 v1.28.x） | 推理引擎 | MIT | https://github.com/microsoft/onnxruntime |
| paddle2onnx（自备模型转换，可选） | Paddle 推理模型 → ONNX | Apache-2.0 | https://github.com/PaddlePaddle/Paddle2ONNX |

## Go 依赖（直接依赖，间接依赖均为 MIT/BSD/Apache-2.0 同级宽松协议，逐项见各模块 LICENSE）

| 依赖 | 用途 | 许可 |
|------|------|------|
| github.com/gin-gonic/gin | HTTP 框架 | MIT |
| gorm.io/gorm | ORM | MIT |
| github.com/glebarez/sqlite | 纯 Go SQLite 驱动 | MIT |
| github.com/yalue/onnxruntime_go | ONNX Runtime Go 绑定 | MIT |
| golang.org/x/image | bmp/tiff/webp 图像解码 | BSD-3-Clause |
| github.com/dslipak/pdf | PDF 文本层提取 | BSD-3-Clause |
| github.com/pdfcpu/pdfcpu | PDF 页面图像提取 | Apache-2.0 |

## 前端依赖

| 依赖 | 许可 |
|------|------|
| vue / vue-router | MIT |
| vite / @vitejs/plugin-vue | MIT |

## 模型（全部 Apache-2.0，台账唯一权威见 `models/README.md`）

| 模型 | 上游 / 转换 | 许可 | 上游项目 |
|------|------------|------|---------|
| PP-OCRv4 det/rec（ch_PP-OCRv4_*_infer） | PaddleOCR → RapidOCR ONNX | Apache-2.0 | https://github.com/PaddlePaddle/PaddleOCR · https://github.com/RapidAI/RapidOCR |
| PP-OCRv5 det/rec/cls（ppocrv5-mobile） | PaddleOCR → ONNX | Apache-2.0 | https://github.com/PaddlePaddle/PaddleOCR |
| PP-OCRv6 det/rec（tiny/small/medium） | PaddlePaddle 官方 ONNX 导出 | Apache-2.0 | https://github.com/PaddlePaddle/PaddleOCR |
| 行方向分类 cls.onnx | PaddleOCR | Apache-2.0 | https://github.com/PaddlePaddle/PaddleOCR |
| 整图方向 orient.onnx（PULC text_image_orientation） | PaddleClas → paddle2onnx | Apache-2.0 | https://github.com/PaddlePaddle/PaddleClas |
| 清晰度 quality.onnx（PULC clarity_assessment） | PaddleClas → paddle2onnx | Apache-2.0 | https://github.com/PaddlePaddle/PaddleClas |
| 识别字典（ppocr_keys_v1 / ppocrv5_dict 等） | PaddleOCR | Apache-2.0 | https://github.com/PaddlePaddle/PaddleOCR |

Apache-2.0 模型再分发时须保留上述署名与许可声明；对模型文件的修改应按该协议显著标明。
`models/download_models.sh` 会在各模型目录放置对应上游 LICENSE 原文（Apache-2.0），供下载方就地留存。

## 免责声明

本项目及其依赖的第三方组件与模型均按「原样」提供，不附带任何形式的担保；各组件的
担保条款以其自身许可文本为准。

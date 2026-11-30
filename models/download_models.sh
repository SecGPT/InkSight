#!/usr/bin/env bash
# 下载 PP-OCR v4/v5/v6 离线模型（ONNX格式）+ 识别字典 + 整图分析模型（PULC）
# 用法: bash models/download_models.sh [v4|v5|v6|insight|all]（默认 all）
# 源: PP-OCR 来自 HuggingFace（经 hf-mirror.com 镜像）；
#     整图分析（orient/quality，PULC 经 paddle2onnx 转换）来自 mica-ai 仓库（Apache-2.0）
# 注: onnxruntime 运行库由 libs/download_libs.sh 自行下载（见 libs/README.md）
set -e

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
MODELS="$ROOT/models"
HF="https://hf-mirror.com"
# PULC 整图分析模型（Apache-2.0，mica-ai paddle2onnx 转换产物）：
# jsdelivr CDN 为主源（raw.githubusercontent 部分网络不可达），失败可手动换 raw 源
MICAI="https://cdn.jsdelivr.net/gh/lets-mica/mica-ai@master/model-tools/classify/models"
MICAI_RAW="https://raw.githubusercontent.com/lets-mica/mica-ai/master/model-tools/classify/models"
# 各上游 LICENSE（均为 Apache-2.0）随模型分发至对应目录——模型经本脚本分发即构成再分发，
# 须就地保留许可原文；获取失败不阻塞模型下载（许可台账见 models/README.md）
RAPIDOCR_LIC="https://cdn.jsdelivr.net/gh/RapidAI/RapidOCR@main/LICENSE"
RAPIDOCR_LIC_RAW="https://raw.githubusercontent.com/RapidAI/RapidOCR/main/LICENSE"
PADDLEOCR_LIC="https://cdn.jsdelivr.net/gh/PaddlePaddle/PaddleOCR@v2.7.0/LICENSE"
PADDLEOCR_LIC_RAW="https://raw.githubusercontent.com/PaddlePaddle/PaddleOCR/v2.7.0/LICENSE"
PADDLECLAS_LIC="https://cdn.jsdelivr.net/gh/PaddlePaddle/PaddleClas@release/2.5/LICENSE"
PADDLECLAS_LIC_RAW="https://raw.githubusercontent.com/PaddlePaddle/PaddleClas/release/2.5/LICENSE"
lic() { # lic <上游url> <raw回退url> <目标目录>
  dl "$1" "$3/LICENSE" || dl "$2" "$3/LICENSE" \
    || echo "  ⚠️ LICENSE 获取失败（不影响模型），许可信息见 models/README.md"
}
V6_TIER="${OCR_V6_TIER:-tiny}"   # v6规格: tiny(默认) / small / medium
[ $# -eq 0 ] && set -- all       # 无参默认 all（与用法说明一致）

dl() { # dl <url> <dest>（失败清理半截文件，供多源回退）
  local url="$1" dest="$2"
  mkdir -p "$(dirname "$dest")"
  if [ -s "$dest" ]; then echo "  已存在 $(basename "$dest")，跳过"; return 0; fi
  echo "  下载 $(basename "$dest") ..."
  if curl -fSL --retry 3 --connect-timeout 20 "$url" -o "$dest"; then return 0; fi
  rm -f "$dest"
  return 1
}

want() { [ "$1" = "all" ] || [ "$1" = "$2" ]; }

# ---- PP-OCRv4 (RapidOCR 转换的ONNX，含中文mobile det+rec) ----
if want "$1" all || want "$1" v4; then
  echo "==> PP-OCRv4 (mobile, RapidOCR ONNX)"
  dl "$HF/SWHL/RapidOCR/resolve/main/PP-OCRv4/ch_PP-OCRv4_det_infer.onnx" "$MODELS/v4/det.onnx"
  dl "$HF/SWHL/RapidOCR/resolve/main/PP-OCRv4/ch_PP-OCRv4_rec_infer.onnx" "$MODELS/v4/rec.onnx"
  dl "https://raw.githubusercontent.com/PaddlePaddle/PaddleOCR/v2.7.0/ppocr/utils/ppocr_keys_v1.txt" "$MODELS/v4/dict.txt"
  lic "$RAPIDOCR_LIC" "$RAPIDOCR_LIC_RAW" "$MODELS/v4"   # v4 ONNX 为 RapidOCR 转换产物
  cat > "$MODELS/v4/engine.json" <<'EOF'
{"det_thresh":0.3,"det_box_thresh":0.6,"det_unclip_ratio":1.5,"det_limit_side_len":960,
 "rec_image_height":48,"rec_max_width":1280,"note":"PP-OCRv4 mobile (RapidOCR ONNX)"}
EOF
fi

# ---- PP-OCRv5 (mobile det+rec + 方向分类 + 字典) ----
if want "$1" all || want "$1" v5; then
  echo "==> PP-OCRv5 (mobile, ONNX)"
  dl "$HF/bukuroo/PPOCRv5-ONNX/resolve/main/ppocrv5-mobile-det.onnx" "$MODELS/v5/det.onnx"
  dl "$HF/bukuroo/PPOCRv5-ONNX/resolve/main/ppocrv5-mobile-rec.onnx" "$MODELS/v5/rec.onnx"
  dl "$HF/bukuroo/PPOCRv5-ONNX/resolve/main/ppocrv5-cls.onnx" "$MODELS/common/cls.onnx"
  dl "$HF/bukuroo/PPOCRv5-ONNX/resolve/main/ppocrv5_dict.txt" "$MODELS/v5/dict.txt"
  lic "$PADDLEOCR_LIC" "$PADDLEOCR_LIC_RAW" "$MODELS/v5"   # v5 上游 PaddleOCR（cls.onnx 同置于 common/）
  cat > "$MODELS/v5/engine.json" <<'EOF'
{"det_thresh":0.3,"det_box_thresh":0.6,"det_unclip_ratio":1.5,"det_limit_side_len":960,
 "rec_image_height":48,"rec_max_width":1280,"note":"PP-OCRv5 mobile (ONNX)"}
EOF
fi

# ---- PP-OCRv6 (官方ONNX导出; 字典内嵌于inference.yml需提取) ----
if want "$1" all || want "$1" v6; then
  echo "==> PP-OCRv6 ($V6_TIER, 官方ONNX)"
  dl "$HF/PaddlePaddle/PP-OCRv6_${V6_TIER}_det_onnx/resolve/main/inference.onnx" "$MODELS/v6/det.onnx"
  dl "$HF/PaddlePaddle/PP-OCRv6_${V6_TIER}_rec_onnx/resolve/main/inference.onnx" "$MODELS/v6/rec.onnx"
  lic "$PADDLEOCR_LIC" "$PADDLEOCR_LIC_RAW" "$MODELS/v6"   # v6 官方导出，上游 PaddleOCR
  if [ ! -s "$MODELS/v6/dict.txt" ]; then
    dl "$HF/PaddlePaddle/PP-OCRv6_${V6_TIER}_rec_onnx/resolve/main/inference.yml" "/tmp/ppocrv6_rec_infer.yml"
    python3 - <<'PYEOF'
import json, sys
def deq(s):
    s = s.strip()
    if len(s) >= 2 and s[0] == "'" and s[-1] == "'": return s[1:-1].replace("''", "'")
    if len(s) >= 2 and s[0] == '"' and s[-1] == '"': return json.loads(s)
    return s
chars, ind = [], False
for line in open('/tmp/ppocrv6_rec_infer.yml', encoding='utf-8'):
    if line.startswith('  character_dict:'): ind = True; continue
    if ind:
        if line.startswith('  - '): chars.append(deq(line[4:]))
        else: break
assert len(chars) > 1000, '字典提取异常'
open('/tmp/ppocrv6_dict.txt', 'w', encoding='utf-8').write('\n'.join(chars))
print(f'  v6字典提取: {len(chars)} 字符')
PYEOF
    mv /tmp/ppocrv6_dict.txt "$MODELS/v6/dict.txt"
  fi
  # v6官方调优参数(thresh 0.2 / box 0.4 / unclip 1.4)
  cat > "$MODELS/v6/engine.json" <<EOF
{"det_thresh":0.2,"det_box_thresh":0.4,"det_unclip_ratio":1.4,"det_limit_side_len":960,
 "rec_image_height":48,"rec_max_width":1280,"note":"PP-OCRv6 $V6_TIER (PPLCNetV4 官方ONNX)"}
EOF
fi

# ---- 整图分析（PULC：整图方向 0/90/180/270 + 清晰度 clear/blur，Apache-2.0）----
# 供 ocr.image_analysis 使用（识别前处理：方向转正 + 清晰度告警），缺失时功能自动关闭
if want "$1" all || want "$1" insight; then
  echo "==> 整图分析 (PULC, mica-ai 转换产物)"
  dl "$MICAI/text_image_orientation.onnx" "$MODELS/common/orient.onnx" \
    || dl "$MICAI_RAW/text_image_orientation.onnx" "$MODELS/common/orient.onnx"
  dl "$MICAI/text_image_orientation_labels.txt" "$MODELS/common/orient_labels.txt"
  dl "$MICAI/clarity_assessment.onnx" "$MODELS/common/quality.onnx" \
    || dl "$MICAI_RAW/clarity_assessment.onnx" "$MODELS/common/quality.onnx"
  dl "$MICAI/clarity_assessment_labels.txt" "$MODELS/common/quality_labels.txt"
  lic "$PADDLECLAS_LIC" "$PADDLECLAS_LIC_RAW" "$MODELS/common"   # PULC 上游 PaddleClas
fi

echo ""
echo "完成。当前模型目录："
find "$MODELS" -type f \( -name "*.onnx" -o -name "*.txt" -o -name "LICENSE" \) -exec ls -lh {} \; | awk '{print $5, $9}'

### 一些工具脚本合并后的脚本

eg:

1. 下载模型

tools hgdownload Graphcore/gpt2-small-ipu --mode dev

2. 将本地模型推送到modelx

tools modelxpush --remote huggingface --project hugginface Graphcore/gpt2-small-ipu  --cache-dir ./datas/


3. 生成git credentials

tools gitcred https://github.com/kubegems/kubegems.git --password password --username username

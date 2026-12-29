#!/bin/bash
cd "$(dirname "$0")" || exit 1
python3 launch.py || read -p "启动失败，请检查 Python 3.12 和网络，按回车退出。"

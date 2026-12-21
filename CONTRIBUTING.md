# 参与 DayKnow

**简体中文** | [English](CONTRIBUTING.en.md)

欢迎提交缺陷报告、文档改进和代码。涉及新命令、SDK 兼容性、存储或外发策略的变更，建议先在 [Issues](https://github.com/sanm00/dayKnow/issues) 说明使用场景。安全问题按[安全报告流程](SECURITY.md)私下处理。

## 本地开发

使用 Go 1.25+、Git、Make 和 Python 3。在仓库根目录运行以下命令。请用虚构数据和临时知识库，避免改动个人笔记。

```sh
make check build
go test -race ./...
python3 scripts/smoke.py bin/dk
export DAYKNOW_HOME="$(mktemp -d)"
bin/dk init
bin/dk import ./docs --scope project --dry-run
```

## 提交变更

1. 从最新 main 创建主题分支，保持单个 PR 的目标明确。用 `gofmt` 格式化改动的 Go 文件。
2. 为新行为补充正常和异常路径测试。涉及导入时检查重复执行、范围隔离及审核状态。用模拟服务测试出站请求。
3. 同步修改中英文文档及更新记录。说明 JSON、SDK 和既有知识库的兼容性，涉及格式变更时提供恢复方式。
4. 提交 PR 时描述动机、验证命令、已知限制。不要附带密钥、真实笔记、个人路径、数据库或构建产物。

提交贡献表示你有权按项目的 [MIT 许可证](LICENSE) 提供这些改动。请遵守[行为准则](CODE_OF_CONDUCT.md)。

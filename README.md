# Shiro Scheduler

面向骁龙手机的开源 Android Root 调度模块。提供省电、均衡、性能三档，支持按应用切换策略、设置整机平均功耗目标和查看本地使用统计。

[下载安装包](https://github.com/luojisama/ShiroScheduler/releases) · [反馈问题](https://github.com/luojisama/ShiroScheduler/issues) · [GPL-3.0-only](LICENSE)

**实验版本**。已在小米 17 Pro Max、Android 17、KernelSU 上验证部分功能。安装前请备份并停用冲突模块。续航收益和刷新率下限尚未验证。应用统计默认开启，可在 WebUI 关闭。

## 本地应用统计

WebUI 的“应用统计”可按日期查看。默认开启，可暂停、清空或按包名排除。排除会移除该包名的历史统计。数据位于手机 /data/adb/shiro_scheduler/usage.json，目录 0700，文件 0600。只保存最近 14 个自然日的包名、模式、使用秒数、有效放电秒数、估算 mWh 及各刷新率的停留秒数。无上传服务。应用切换或每约一分钟写入一次。卸载会清理统计。

使用同一台手机重新连接 ADB，在 PowerShell 7 执行 ./read-usage.ps1，或在 Root 终端执行 /data/adb/modules/shiro_scheduler/bin/shiroctl stats。无需远程常驻连接。collect off、collect on、exclude 包名、include 包名、clear 分别控制统计和删除。按包名关键词跳过常见银行、支付、医疗、密码、输入法等应用，无法穷尽，额外隐私应用可自行排除。包名本身会反映使用偏好，请勿公开数据。

每约 5 秒核对前台应用。跨应用、跨模式、跨日期或长间隔不计。短会话会漏计。充电期间只记使用时间和刷新率。整机平均瓦数 = mWh × 3.6 / 有效放电秒数。包含屏幕、网络和后台等消耗，无法分离某个进程的净能耗。少于一分钟的样本不显示平均功耗，建议比较多日相似场景。

## 主屏刷新率

省电请求 60 或 90 Hz，均衡请求 90 或 120 Hz，性能请求 120 Hz。主屏亮起时按有效预设和负载选择，充电时仍请求刷新率。暂停、息屏、省电模式、温度保护时释放请求。当前小米系统通过核对主屏模式表后请求 SurfaceFlinger 模式，其他机型尝试临时显示偏好。主屏显示刷新率不等于应用渲染帧数。小米可每秒采样一次动态刷新率，其他机型退回 SurfaceFlinger 周期估计。系统可能覆盖请求，静态画面可能低于目标，撤销后也可能等到系统重新选档才生效。

适用于有 Root 权限的 ARM64 Android 13–17 手机。首台验证设备为小米 17 Pro Max，Android 17，KernelSU。其他机型与 Magisk、APatch 尚待实机验证。

## 使用

在 Root 管理器中安装 dist/ShiroScheduler-0.2.0.zip，停用会同时修改 CPU 或后台权重的调度模块，重启。进入 Shiro Scheduler 的 WebUI。没有 WebUI 入口时可使用下面的 Root 命令。Magisk 需要能提供兼容 ksu.exec 接口的 WebUI 宿主才能使用图形界面。

| 预设 | 小米自动目标 | 日常起始策略 |
| --- | --- | --- |
| 省电 | 2.41 W | 后台权重 80%，触摸加速时长 70%，WALT 高负载阈值增加 4 个百分点 |
| 均衡 | 2.65 W | 后台权重 90%，触摸加速时长 85%，阈值增加 2 个百分点 |
| 性能 | 不限制 | 保留系统设置 |

各档独立保存自动、不限制或 0.50–20.00 W，步长 0.05 W。“不限制”关闭功耗反馈，保留所选档位的基础策略。“暂停”会撤销模块当前持有的设置，选择模式可重新启用。“恢复默认设置”清除各档功耗和应用规则，保留本机能耗基线。

仅在亮屏放电时统计。累计约 5 分钟有效亮屏样本后显示平均功耗。短暂息屏时暂停并剔除间隔能量，超过 120 秒或充电清空窗口和图表。图表每分钟保留一条滚动均值，最多 60 条。剩余亮屏时间按当前均值、3.9 V 和剩余至 5% 的电量估算。切换应用、亮度或网络后会变化。

平均值超过目标 5% 或低于目标 7% 时，每分钟最多调整一级，允许短时峰值。范围仅限后台权重、触摸加速时间及已识别的 WALT 阈值。无 CPU、GPU 最高频率写入，无网络、亮度、刷新率或温控更改。目标过低时实际功耗可能长期超出。

## 场景和兼容性

- 前台应用约每 5 秒检查一次。切换后先保留系统设置 5 秒。轻负载视频可加强一级，CPU 或 GPU 忙碌时减弱或撤回调节。应用识别基于包名规则，不能保证每个游戏、相机或通话都能识别。
- 未识别的应用默认使用系统调度，可在“应用设置”填写包名并选档。已识别的保护场景、重载和无可靠电量计的设备优先保留系统策略。息屏与充电时轮询间隔为 15 秒，未持有唤醒锁。
- 其他已识别 SoC 在自动模式下先积累 6 小时有效基线，按原厂平均功耗除以 1.05 作为均衡参考，省电再除以 1.1。首次估计采用容量与曲线先验，自定义目标可跳过学习。未识别的 SoC 仅监测。版本指纹或内核变化会重采基线。
- 支持列表和曲线在 model.go。参考 [SOCPK](https://www.socpk.com/) 和 [GB6 多核拟合曲线](https://geekerwanbenchmark.com/zh/cpu-multi-core-efficiency-curve/)，取每瓦分数达到已观察最高值 95% 的候选区间。最佳点较高的平台减少触摸与 WALT 调节幅度。缺失数据不补造。此区间不能直接套在电池侧。当前实现没有逐核能耗寻优。
- 按电池 charge_counter 的变化量与分段平均电压积分，取最近 300 秒。充电、时间跳变、大幅计量跳变会重置窗口。current_now 的绝对值仅用于瞬时显示。依赖标准 µAh、µV、µA 和十分之一摄氏度单位。

## Root 命令

```sh
cd /data/adb/modules/shiro_scheduler/bin
./shiroctl status
./shiroctl probe
./shiroctl mode balanced
./shiroctl limit save 2.35
./shiroctl limit balanced -1
./shiroctl limit performance 0
./shiroctl app com.example.reader save
./shiroctl app com.example.reader remove
./shiroctl pause
./shiroctl resume
./shiroctl reset
```

- 模式参数为 save、balanced、performance。-1 表示自动，0 表示不限。
- 数据位置为 /data/adb/shiro_scheduler。配置和恢复记录仅限 Root。调节前记录原值，若外部改写则停止控制冲突项。本次开机连续崩溃三次后暂停。停用或卸载后重启。要恢复 Tuner，先停用 SDS，再启用原 Tuner 并重启。

## 开发

安装 Go 1.23 和 Python 3，在 SDS 目录运行 `python build.py`。脚本运行模型测试、交叉编译 Android ARM64 程序并打包。Windows 上通过 `go test model.go model_test.go compat_test.go usage.go usage_test.go` 测试通用代码。Android 专用节点测试仅当 SHIRO_NODE_TEST=1 时执行，需 Root，先暂停其他调度，测试过程会短暂改变参数。

ui-test.cjs 使用 playwright-core 和 EDGE 环境变量指定的浏览器，生成 dist/preview.png。observe.ps1 以 15 秒间隔记录状态，meter.ps1 独立读取 5 分钟电量计。两者都接受 -Serial，CSV 不记录应用包名。

## 贡献与许可

欢迎提交 Issue 或 Pull Request。请注明机型、系统、Root 方案、复现步骤和预期行为。请勿上传原始应用统计、设备标识或个人数据。项目使用 GNU GPL v3.0 only 许可。

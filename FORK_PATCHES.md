# Fork 补丁台账 (`sjnhnp/tsubasa`)

- **上游仓库**：`https://github.com/AFK-in-RL/tsubasa.git`
- **基准提交（Base Commit）**：`59cd1f2`（`tsubasa 314.72` + PR #104/#105/#107/#108/#109/#114/#116/#119）
- **上次合并记录**：2027-01-01 智能合并上游 `f0c1994..59cd1f2`（0 冲突自动合并：PR #104 nonce 栈上分配、#105 FEC `gen_lut` 预取修正、#107 Careful Resume 乱序报告忽略、#108 stream ready 列表复用清理、#109/#119 knock 改进、#114 path news 订阅时序、#116 `Config.logf`/`notef` 指针接收者）。
- **授权提示**：仓库使用 **PolyForm Noncommercial License 1.0.0**；向 `AFK-in-RL/tsubasa` 提 PR 需按 `CONTRIBUTING.md` 同意非商用/商用双授权。
- **用途**：记录本 fork 相对上游的全部自定义修复与优化，供后续**智能合并上游（rebase / merge）**时逐项判定保留、丢弃或人工融合。
- **备注**：本次修改按需求未执行本地编译与测试，推送后请在 GitHub Actions CI 或目标 Linux/Windows 环境核验构建与测试结果。

---

## 补丁总览

### A. P0 高危安全 / 崩溃 / 卡死修复

| ID | 优先级 | 文件 | 关键符号 | 改动摘要 | 合并上游策略 |
|---|---|---|---|---|---|
| `T-SEC-01` | P0 | `relay/look.go` | `Server.lookSegment` | *(上游 `313.90` 已原生实现 `s.mayLook(addr, start)` + `s.segLook.Offer(..., only)` + `s.keys.gate.spent(looking, ...)`，已采纳上游版本。)* | 已并入上游。 |
| `T-SEC-02` | P0 | `internal/mimic/tlsseg.go` | `Server.answerTLSSegments`, `SegAcceptor.Offer`, `roomLocked`, `segFlight.gather` | 采纳上游 `313.90` `Offer(from, seg, only)` 签名与 `told` 结构（`answerTLSSegments` 参数顺序 `record, only, most, refuse`）；保留 `a.mu` 锁外执行密码学试验（`f.answering` 防重入）、`acceptorMaxPerIP = 16`、`roomLocked` 未应答淘汰及 `maxSegFlightBytes = 16 KiB` 上限。 | 合并时重点检查 `a.mu` 锁范围与 `f.answering` 状态机。 |
| `T-SEC-03` | P0 | `relay/ports.go` | `PortSet.note`, `prune`, `portVia`, `maxSocks` | `portVia.sock` 从 `uint8` 扩为 `uint16`（`maxSocks = 1 << 16`）；为 `p.via` 加 `maxVia = 4096` 上限，未认证条目 TTL 缩短至 `viaTemp = 30s`，满时优先清理过期项与最旧 `!sure` 条目。 | 若上游未对 `PortSet.via` 限容或未扩 `sock` 位宽，必须保留。 |
| `T-BUG-01` | P0 | `netstack/own.go` | `Engine.ownOf`, `own.trim` | `ownOf` 增加 `off := int(t.DataOffset()); off < header.TCPMinimumSize \|\| off > len(t)` 越界检查，防 `eachSACK` panic；`own.trim` 判空并将排空后的 `f.out` 置 `nil` 释放底层数组。 | 若上游未补 `DataOffset` 检查，必须保留。 |
| `T-SEC-04` | P0 | `mesh/order.go`, `mesh/invite.go`, `mesh/inside.go` | `Map.settle`, `Map.signs`, `Map.tidy`, `Map.At` | `settle()`（已适配上游 `314.67` 单遍 `first(i *node)` 结构，修复 issue #101）结算邀请证书时清空 `c.Behind = nil`；`tidy()` 对仍由邀请人签名的证书清空 `c.Behind = nil`；`Map.At` 跳过 `n.guest()`；`signs()` 对 `n.cert.Rank + 1` 做 `math.MaxUint32` 溢出防护，`settle()` 加 `rank > 0` 检查。 | 安全关键。上游若已用其他方式限制邀请证书 `Behind`/`Rank`，以更严格版本为准。 |
| `T-BUG-02` | P0 | `relay/relay.go` | `Client.pumpLocal` | 遇到 `net.ErrClosed`/`os.ErrClosed` 立即退出，其他读取错误记录日志并退避 50ms（监听 `ctx.Done()`），消除 100% CPU 空转。 | 若上游仍直接 `continue`，必须保留。 |
| `T-BUG-03` | P0 | `netstack/stack.go` | `stackTCP.Cut` | `<-told` 增加 2s 超时保护后再调用 `t.ep.Abort()`，防永久泄漏 goroutine/endpoint。 | 上游未加超时前保留。 |

### B. P1 核心吞吐 / 多核扩展 / 传输层算法与内存

| ID | 优先级 | 文件 | 关键符号 | 改动摘要 | 合并上游策略 |
|---|---|---|---|---|---|
| `T-PERF-01` | P1 | `cmd/tsubasa-tun/main.go` | `main`, `tunServerOptions`, `runTunServer` | 暴露 `-workers` 参数（默认 `1`），传入 `cfg.Workers` 并在 `workers > 1` 时开启 `SO_REUSEPORT` (`reusePort = opts.workers > 1`)。 | 若上游未在 `tsubasa-tun` 暴露 `-workers`，保留。冲突通常位于 `flag` 定义附近，易解。 |
| `T-PERF-02` | P1 | `relay/hub.go` | `tunHub.run`, `hubWorker`, `hubShard` | `GOMAXPROCS > 1` 时按目标 IP FNV-1a 哈希将出站编码加密与发包分片到 `min(GOMAXPROCS, 16)` 个 worker（队列 64），单核维持原零拷贝直通；`hubBufPool` 在 `out.send()` flush 后才归还。 | 若上游重构 `tunHub`，注意保留「单核直通 + 多核按目标 IP 保序分片 + flush 后回收缓冲」的语义。 |
| `T-PERF-03` | P1 | `relay/relay.go` | `Server.mu`, `session`, `hinted`, `settle`, `inPlaceOf`, `live` | 将 `Server.mu` 改为 `sync.RWMutex`（与未改动文件的 `.Lock()`/`.Unlock()` 完全兼容），热路径只读查表全部切到 `RLock()`/`RUnlock()`。 | 上游若进一步做分片 map / `sync.Map`，优先采纳上游；否则保留 `RWMutex`。 |
| `T-BUG-04` | P1 | `internal/stream/stripe.go` | `onRepair`, `freeRepairs`, `recvAdvance`, `setsBelow`, `setWhole` | `onRepair` 入队前对 `f.seed` 去重，避免重复 repair 触发无效高斯消元及填满 `2*k+8` 导致卡死；repair 字节改用 `c.spare.get` 并在 `freeRepairs` 统一归还。 | 极高价值修复，上游未合并前必须保留。 |
| `T-MEM-01` | P1 | `internal/cc/cc.go` | `Estimator.OnSend`, `OnAck`, `Reset`, `span` | `OnSend` 增加 `sentPkts` 与 `maxSendRing = 1 << 20`，按 `cwnd/mss` 与真实在途包数限制 `e.sent` 倍增，防止安静路径被共享 session counter 拖爆；`OnAck` clamp `got <= own` 防 `ownLost` 倒退；`span` 的 `kinds` 改 `[8]kind` 栈数组。 | 合并时特别核对 `e.sentPkts` 增减与 `Reset()` 归零逻辑。 |
| `T-MEM-02` | P1 | `internal/frame/reasm.go` | `Reassembler` | 增加全局缓冲上限 `maxReasmBytes = 8 MiB`；以有序区间 `spans []span` + `copy()` 替代 `[]bool` 逐字节循环；`msgID` 冲突时忽略旧序 `int32(f.Seq-p.seq) < 0`；嵌入双向链表实现 O(1) FIFO 淘汰。 | 与上游冲突较大时整文件比对：确认仍具备字节上限、区间覆盖、旧序过滤、FIFO 淘汰四项属性。 |

### C. P2 稳定性 / GC 瘦身 / 伪装与跨平台优化

| ID | 优先级 | 文件 | 关键符号 | 改动摘要 | 合并上游策略 |
|---|---|---|---|---|---|
| `T-BUG-05` | P2 | `internal/stream/stripe.go`, `internal/stream/lane.go` | `stripeAdd`, `halve`, `stripeDone`, `laneGone`, `look` | `beside` 升级为 `brief` 时补入 `c.briefs`；`halve`/`stripeDone`/`laneGone` 补 `c.briefStale = true`；`uneven.fates` 入口 clamp `dl ∈ [0, dn]`；`setsBelow` 位图扩至 `[2]uint64`。 | 上游未修前保留。 |
| `T-BUG-06` | P2 | `internal/stream/conn.go`, `brief.go`, `datagram.go`, `bytequeue.go` | `onPacketOn`, `twice`, `fill`, `reap`, `briefTimer`, `nextDatagram`, `fillDatagrams`, `discard` | `onPacketOn` 拒绝 `of < c.store.base`（叠加 `c.noRoom && c.ahead`）；`queueWindowUpdates` 快照复用已采纳上游 `c.all` / PR #89；`bytequeue.discard` 已适配上游 `313.71` `chunk{}` / `c.bytes()` / `q.letGo(c)` 并保留 `orig[:0]`；`twice` 位图扩至 `uint64`；`forgotten` 保持上游 `>1024` 策略并保留 `origGone` 归位/压缩；其余前移消费队列清空重置 `orig[:0]`。 | 保留未合并项；已与上游 `313.71` + PR #89 融合。 |
| `T-CC-02` | P2 | `internal/cc/view.go`, `internal/cc/rate.go` | `View`, `lossFactor` | `OwnLoss` clamp 到 `[0, 1]`（保留上游 `313.90` `Scarce`/`Left`）；`lossFactor()` 已适配上游 `314.67` `1/(alikeShare*b.bw.in)`（仅在 `b.bw.in <= 0` 时回退 `20.0` 防除零）。 | 小改动，上游未合并前保留。 |
| `T-FEC-01` | P2 | `internal/fec/fec.go` | `sweep`, `retireOld`, `gen`, `Begun`, `Shortfalls` | `d.rebuilt`/`d.order` 清空重置 `orig[:0]`；`d.retiredList` 引入 `retiredHead` 定期压缩；`d.newest` 改为 `int32` wrap-safe 比较。*(注：`along.go` 的 `lengths4` 与栈数组优化已由上游 PR #67/#71 取代并采纳。)* | 小改动，易 rebase。 |
| `T-ORD-01` | P2 | `internal/reorder/reorder.go`, `sizing/sizing.go`, `internal/frame/frame.go` | `retire`/`skipTo`/`Push`, `Validate`, `zeroPad`/`Join` | `reorder.retire` 仅在移除槽位等于 `b.since` 时重扫环；`sizing.Validate` 补 `p.Win.Lo <= p.Overhead+p.FragHdr+1`；`zeroPad` 改用 `slices.Grow`+`clear`；`Join` 加 `len(fields) > 0xFFFF` panic 保护。 | 小改动，易 rebase。 |
| `T-MIM-01` | P2 | `internal/mimic/acceptor.go`, `carrier.go`, `probe.go`, `template.go` | `Acceptor.Offer`, `Server.answer`/`answerFlight`, `SetQUICFlights`, `ProbeRelay`, `Template.build` | `answer` 返回 `name` 消除二次 `ReadClientInitial` 解析；`a.mu` 锁外执行密码学试验（保留上游 `313.90` `told`/`acceptorMaxDatagram = 1500`）；`roomLocked` 增加 `acceptorMaxPerIP = 16`；`SetQUICFlights` 按最大 20B `clientSCID` 校验并在超限时回退默认计划；`ProbeRelay` 保留 `probeMaxPerIP = 16` 并合入上游 `probeMaxDatagram = 2048`；`ExtEarlyData` 限定插入 GREASE 括号内。 | 保留 `Server.Answer` 对外签名兼容。合并时核对 `answerFlight` 返回值数量。 |
| `T-FTCP-01` | P2 | `internal/faketcp/listener_linux.go` | `makeRoom`, `write`, `has` | `makeRoom` 仅驱逐 `theSystems`（保护 `aStrangers`）；`p.waits` 加 `maxWaitBytes = 64 KiB` 总字节上限。 | 上游未合并前保留。 |
| `T-NET-01` | P2 | `netstack/netstack.go`, `netstack/originate.go` | `onUDP`, `copyIdle`, `AddAddress`, `DialContext` | `onUDP` 融合上游 `313.70` `memory.Full()` 与 `maxUDPFlows = 2048` 并发上限；`copyIdle` 改 `atomic.Int64` + 周期 `AfterFunc` 替代每包 `Reset`；`Originator` 有 IPv6 地址时查询 `"ip"` 而非 `"ip4"`。 | 易 rebase。 |
| `T-REL-01` | P2 | `relay/relay.go`, `batch_linux.go`, `multiwire.go`, `carry.go`, `undertcp.go`, `streams.go`, `hold.go` | 多处 | `closeSession`（已适配上游 `314.03` variadic `over ...*serverSession`）/`adopt` 停 `ss.rbTimer` 并清理 `ss.paths` 的 `s.hints`；`farewell` 判 nil；`dialFirst` 错误关 `wc`；`dialPlace` 结合上游 `mine`/`!late` 仅在 `auto` 翻转 `overTCP`；`batch_linux.go` 已适配上游 `314.72` `unix.Mmsghdr` 预分配 `b.oob` 并保留 `clear(oob)`；`multiWire` 保留 `pw.stop` 并合入上游 `313.90` `flowState`/`parted`；`carry.go` 丢包计入 `shed` 并改 `RWMutex`；`openUnderTCP` 失败恢复 `MaxWire`（合入上游 `c.noTCP` 去重日志）；`c.learned` 按 server 合并；`sendStreamBatch` 采纳上游 `sealingFor` 并保留 `defer clear`；`hold.go` 负值保护。*(注：`cmd/tsubasa-tun/control.go` 的 `0600` 权限已由上游 `313.33` `local.Listen` 取代。)* | 极小的局部修复，逐项对比上游是否已合入。 |
| `T-TUN-01` | P2 | `tun/tun_windows.go` | `Device.Read`, `Write`, `Close` | 合入上游 `events [3]windows.Handle`（防 GC 栈移动）并保留 `rmu`/`wmu` 读写双环锁；移除 `RtlMoveMemory` syscall 改用 `copy` + `unsafe.Slice((*byte)(unsafe.Add(nil, r1)), ...)`（通过 `go vet` 零警告）。 | 上游若未优化 Wintun，保留。 |
| `T-MISC-01` | P2 | `internal/dht/dht.go`, `internal/update/update.go`, `subscribe/subscribe.go` | `look`, `open`/`unpack`, `tryBase64` | `dht.look` 限制 `all` 最大 512 项（保留在途未回包项）；`update.open` 适配上游 `ask(ctx, c, ...)` 并保留仅限 `https` 重定向，`unpack` 补 `defer z.Close()`；`tryBase64` 改单趟 `strings.Builder` 去空白。 | 小改动，易 rebase。 |
| `T-OPS-01` | Ops | `.github/workflows/release.yml`, `deploy/install.sh`, `internal/update/update.go` | `release`, `install.sh`, `from`, `author` | 新增服务端一键发布工作流（版本自动递增、各系统勾选、`build-tools` 放 `wintun` 零 cache、直接发布不留附件、支持 `UPDATE_SIGNING_KEY` 自动签名，发布说明含一键命令）；新增 `deploy/install.sh` 从 `sjnhnp/tsubasa/releases/latest` 校验安装并无感 `systemctl reload`；`update.from` 改指 `https://github.com/sjnhnp/`，`update.author` 已替换为本 fork 自有 Ed25519 公钥（`HKNk6SwX0vML9DSp74X02C5ruMA4mEfsI7WSUrxrSbU=`）。 | fork 专属配置，合并上游时保留 `sjnhnp/` 指向与自有 `author` 公钥。 |

---

## VPS 一键安装 / 无感升级与自有签名

```sh
# 升级现有 VPS（自动无感 reload）
curl -fsSL https://raw.githubusercontent.com/sjnhnp/tsubasa/main/deploy/install.sh | sudo sh

# 全新 VPS（顺便安装 systemd unit 和 tun.env 模板）
curl -fsSL https://raw.githubusercontent.com/sjnhnp/tsubasa/main/deploy/install.sh | sudo sh -s -- --install-service

# 顺便装齐 tsubasa-server / client / middle（加 --all），或指定版本（--version 313.06）
curl -fsSL https://raw.githubusercontent.com/sjnhnp/tsubasa/main/deploy/install.sh | sudo sh -s -- --all --version 313.06
```

- **内置 `-update` 签名**：`internal/update/update.go` 的 `author` 已设为本 fork 自有 Ed25519 公钥（私钥位于维护者本机 `~/.tsubasa/release.key`，不入库）。在 GitHub 仓库 **Settings → Secrets and variables → Actions** 中新增 Secret `UPDATE_SIGNING_KEY`（值为私钥文件里的单行 base64），之后每次跑 `release` 工作流会自动签出 `SHA256SUMS-<version>.sig`。

---

## 刻意未改动 / 留待上游评估的项

- **`internal/fec/along.go` (`Sent.Repair` / `Came.Repair` 池化)**：调用方直接持有 `Sent.Repair` 返回切片，且 `Came.Repair` 会把 `r.b` 留在 `c.rows` 并经 `found()` 别名导出；强行池化会引入 use-after-free，故未改。
- **`link/link.go` (`Link.decode` 非流帧拷贝)**：调用方依赖非流帧独立所有权（例如 `ss.early.add` 依赖该拷贝保证无别名），未改变语义。
- **`relay/users.go` (`keyring.update` tombstone)**：移除槽位索引会破坏进行中握手，需协议级版本号改造，暂留上游设计。
- **`cmd/tsubasa-tun/modeflags.go`**：未额外改动；`-workers` 参数直接放在 `cmd/tsubasa-tun/main.go`。
- **文档中的 `internal/mimic/acceptor.go` 与 `tlsseg.go` 兼容**：外部签名 `mimic.Server.Answer`、`mimic.SegAcceptor.Offer` 均保持向后兼容。

---

## 后续智能合并上游 Playbook

1. **拉取上游并创建对比分支**：
   ```sh
   git remote add upstream https://github.com/AFK-in-RL/tsubasa.git  # 若未添加
   git fetch upstream
   git checkout -b sync-upstream
   git merge --no-commit --no-ff upstream/main
   ```
2. **检查上游 CHANGELOG / git log**：查看上游是否已合并本表中对应 ID 的修复（特别是安全项 `T-SEC-01..04` 与传输项 `T-BUG-04`、`T-MEM-01`、`T-PERF-01..03`）。**上游已实现且更优的，直接选用上游版本并从本表删除对应行。**
3. **高概率冲突文件核查点**：
   - `relay/relay.go`：保持 `Server.mu` 为 `sync.RWMutex`、`pumpLocal` 退避、`rbTimer.Stop()`、`farewell`/`dialFirst`/`dialServer` 保护。
   - `relay/hub.go`：若上游变动 `tunHub`，核对 `hubBufPool` 必须在 `out.send()` 之后归还且不阻塞单核路径。
   - `internal/mimic/tlsseg.go` & `acceptor.go` & `carrier.go`：核对 `answerFlight` 返回值个数、`OfferFor`、`a.mu` 锁外试验、`acceptorMaxPerIP`。
   - `internal/stream/stripe.go` & `conn.go`：核对 `onRepair` 的 `f.seed` 去重、`freeRepairs`、`c.snapStreams`、`of < c.store.base`、`orig[:0]` 归位。
   - `internal/cc/cc.go`：核对 `sentPkts`、`maxSendRing` 与 `OnAck` 的 `got <= own`。
   - `internal/frame/reasm.go`：确保字节上限、区间覆盖、旧序过滤、FIFO 淘汰四项仍在。
4. **验证与记录**：在 CI 或本机跑 `go vet ./... && go test ./...`，并更新本文件顶部的 `Base Commit`。

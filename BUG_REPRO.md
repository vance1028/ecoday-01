# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

所有读数都被判成超标了，连明明达标的也一样，帮我修掉。

服务把每条读数按指标的分级限值判优、良、轻度、中度、重度五档，优与良算达标。现在的表现：

1. GET /api/readings/RD-000001/check 返回 500，body 是 {"code":"","detail":"<nil>"}；这条是城东空气自动监测站 2026-08-15 00:00 的 PM25，值 60，限值 75，本该达标并返回 200；
2. code 字段是空字符串，detail 是字面的 <nil>，看不出到底违反了哪条规则；
3. 湿地公园那个点位一整天 24 小时全部达标（日均 30.0，优），但这 24 条读数的 /check 全都是 500；
4. 超标的读数反而是对的：08:00 那条 PM25 是 120，/check 正确返回 422、code 是 LIMIT_EXCEEDED；
5. 日均判定一样：城东 PM25 日均 67.0 是良、达标，但同一个点位同一天的日均判定也报失败；化工园区日均 85.0 轻度超标，报失败是对的；
6. GET /api/readings/{id}/verdict 完全正常，compliant 字段该 true 的都是 true；
7. GET /api/boards 也正常，天蓝榜达标 2/4、水清榜 2/3、地绿榜 1/2，和人工核对一致；
8. 读数不存在时返回 404 是对的，指标没有限值时返回 404 也是对的；
9. 命令行完全正常，overview / board / exceed 的数字都对。

复现：GET /api/readings/RD-000001/check，看状态码与 code 字段。

期望行为：
- 达标的读数判定要返回「没问题」：/check 返回 200、body 里 compliant 为 true；
- 超标的读数返回 422、code 为 LIMIT_EXCEEDED，detail 里带上点位、指标、实测值与限值；
- 日均判定同理：日均达标返回「没问题」，日均超标返回 LIMIT_EXCEEDED；
- 达标判定的结论必须和 /verdict 的 compliant 字段、以及三张榜上的达标数完全一致；
- 读数不存在仍返回 404，指标没有限值仍返回 404。

2026-08-15 那天全网 199 条读数里只有 39 条越过了限值（GET /api/exceedances 的 count 就是 39），所以达标判定失败的条数也应该正好是 39 条，不该是 199 条。

仓库里已有覆盖这个行为的测试。修完请保证 go test ./... 全绿。

## 含 Bug 版本

- 仓库：vance1028/ecoday-01
- 仓库地址：https://github.com/vance1028/ecoday-01.git
- parent SHA：970933bac1b9a4e92fc80cf8f6b64a1d4c38e7a6

## 复现步骤

```bash
git clone -- https://github.com/vance1028/ecoday-01.git bug-repro
cd bug-repro
git checkout --detach 970933bac1b9a4e92fc80cf8f6b64a1d4c38e7a6
go test ./internal/monitor/ -run TestCheckReports -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/monitor/ -run TestCheckReports -count=1 -v
=== RUN   TestCheckReportsNilForACompliantHour
    check_behavior_test.go:57: Check(RD-000001) for ST-AIR01 PM25 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000013) for ST-AIR01 PM25 12:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000025) for ST-AIR01 O3 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000049) for ST-AIR02 PM25 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000072) for ST-AIR02 PM25 23:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000073) for ST-AIR03 PM25 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000097) for ST-WAT01 CODMN 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000145) for ST-WAT02 CODMN 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000193) for ST-SOL01 PBSOIL 08:00 returned <nil>, want nil
--- FAIL: TestCheckReportsNilForACompliantHour (0.00s)
=== RUN   TestCheckReportsNilThatComparesEqualToNil
    check_behavior_test.go:71: Check returned a non-nil error <nil> for a compliant hour; CodeOf says "", which is the signature of a typed nil pointer sitting in an error interface
--- FAIL: TestCheckReportsNilThatComparesEqualToNil (0.00s)
=== RUN   TestCheckReportsTheViolationOfAnHourAboveTheLimit
--- PASS: TestCheckReportsTheViolationOfAnHourAboveTheLimit (0.00s)
=== RUN   TestCheckReportsEveryHourOfACleanDay
    check_behavior_test.go:128: Check(RD-000049) at 00:00 returned <nil>
    check_behavior_test.go:133: 24 of the 24 compliant hours of ST-AIR02 came back as failures
--- FAIL: TestCheckReportsEveryHourOfACleanDay (0.00s)
=== RUN   TestCheckReportsTheRightCountOverTheWholeDay
    check_behavior_test.go:156: Check failed on 199 of 199 reading(s) but only 39 went above the limit
--- FAIL: TestCheckReportsTheRightCountOverTheWholeDay (0.00s)
=== RUN   TestCheckReportsTheMissingReading
--- PASS: TestCheckReportsTheMissingReading (0.00s)
=== RUN   TestCheckReportsNilForACompliantDailyAverage
    check_behavior_test.go:184: CheckDaily(ST-AIR01, PM25) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-AIR01, O3) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-AIR02, PM25) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-WAT01, CODMN) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-WAT02, CODMN) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-SOL01, PBSOIL) returned <nil>, want nil
--- FAIL: TestCheckReportsNilForACompliantDailyAverage (0.00s)
=== RUN   TestCheckReportsTheViolationOfADailyAverageAboveTheLimit
--- PASS: TestCheckReportsTheViolationOfADailyAverageAboveTheLimit (0.00s)
=== RUN   TestCheckReportsAgreeWithTheDailyAverage
    check_behavior_test.go:237: ST-AIR01 PM25: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-AIR01 O3: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-AIR02 PM25: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-WAT01 CODMN: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-WAT02 CODMN: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-SOL01 PBSOIL: Daily says compliant=true but CheckDaily returned <nil>
--- FAIL: TestCheckReportsAgreeWithTheDailyAverage (0.00s)
=== RUN   TestCheckReportsTheMissingPointAndIndicator
--- PASS: TestCheckReportsTheMissingPointAndIndicator (0.00s)
=== RUN   TestCheckReportsNilForAFreshlyStoredCompliantReading
    check_behavior_test.go:266: Check of a fresh compliant reading returned <nil>, want nil
--- FAIL: TestCheckReportsNilForAFreshlyStoredCompliantReading (0.00s)
=== RUN   TestCheckReportsNothingForEveryCompliantPointOfTheBoards
    check_behavior_test.go:298: CheckDaily(ST-AIR01, PM25) returned <nil>; CodeOf says ""
    check_behavior_test.go:298: CheckDaily(ST-AIR02, PM25) returned <nil>; CodeOf says ""
    check_behavior_test.go:298: CheckDaily(ST-WAT01, CODMN) returned <nil>; CodeOf says ""
    check_behavior_test.go:298: CheckDaily(ST-WAT02, CODMN) returned <nil>; CodeOf says ""
    check_behavior_test.go:298: CheckDaily(ST-SOL01, PBSOIL) returned <nil>; CodeOf says ""
--- FAIL: TestCheckReportsNothingForEveryCompliantPointOfTheBoards (0.00s)
FAIL
FAIL	ecoday/internal/monitor	0.013s
FAIL

```

stderr：

```text
warning: internal/monitor/check_behavior_test.go has type 100755, expected 100644
warning: internal/monitor/check_behavior_test.go has type 100755, expected 100644

```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/monitor/ -run TestCheckReports -count=1 -v
=== RUN   TestCheckReportsNilForACompliantHour
    check_behavior_test.go:57: Check(RD-000001) for ST-AIR01 PM25 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000013) for ST-AIR01 PM25 12:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000025) for ST-AIR01 O3 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000049) for ST-AIR02 PM25 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000072) for ST-AIR02 PM25 23:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000073) for ST-AIR03 PM25 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000097) for ST-WAT01 CODMN 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000145) for ST-WAT02 CODMN 00:00 returned <nil>, want nil
    check_behavior_test.go:57: Check(RD-000193) for ST-SOL01 PBSOIL 08:00 returned <nil>, want nil
--- FAIL: TestCheckReportsNilForACompliantHour (0.03s)
=== RUN   TestCheckReportsNilThatComparesEqualToNil
    check_behavior_test.go:71: Check returned a non-nil error <nil> for a compliant hour; CodeOf says "", which is the signature of a typed nil pointer sitting in an error interface
--- FAIL: TestCheckReportsNilThatComparesEqualToNil (0.01s)
=== RUN   TestCheckReportsTheViolationOfAnHourAboveTheLimit
--- PASS: TestCheckReportsTheViolationOfAnHourAboveTheLimit (0.01s)
=== RUN   TestCheckReportsEveryHourOfACleanDay
    check_behavior_test.go:128: Check(RD-000049) at 00:00 returned <nil>
    check_behavior_test.go:133: 24 of the 24 compliant hours of ST-AIR02 came back as failures
--- FAIL: TestCheckReportsEveryHourOfACleanDay (0.00s)
=== RUN   TestCheckReportsTheRightCountOverTheWholeDay
    check_behavior_test.go:156: Check failed on 199 of 199 reading(s) but only 39 went above the limit
--- FAIL: TestCheckReportsTheRightCountOverTheWholeDay (0.01s)
=== RUN   TestCheckReportsTheMissingReading
--- PASS: TestCheckReportsTheMissingReading (0.01s)
=== RUN   TestCheckReportsNilForACompliantDailyAverage
    check_behavior_test.go:184: CheckDaily(ST-AIR01, PM25) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-AIR01, O3) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-AIR02, PM25) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-WAT01, CODMN) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-WAT02, CODMN) returned <nil>, want nil
    check_behavior_test.go:184: CheckDaily(ST-SOL01, PBSOIL) returned <nil>, want nil
--- FAIL: TestCheckReportsNilForACompliantDailyAverage (0.01s)
=== RUN   TestCheckReportsTheViolationOfADailyAverageAboveTheLimit
--- PASS: TestCheckReportsTheViolationOfADailyAverageAboveTheLimit (0.01s)
=== RUN   TestCheckReportsAgreeWithTheDailyAverage
    check_behavior_test.go:237: ST-AIR01 PM25: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-AIR01 O3: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-AIR02 PM25: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-WAT01 CODMN: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-WAT02 CODMN: Daily says compliant=true but CheckDaily returned <nil>
    check_behavior_test.go:237: ST-SOL01 PBSOIL: Daily says compliant=true but CheckDaily returned <nil>
--- FAIL: TestCheckReportsAgreeWithTheDailyAverage (0.05s)
=== RUN   TestCheckReportsTheMissingPointAndIndicator
--- PASS: TestCheckReportsTheMissingPointAndIndicator (0.01s)
=== RUN   TestCheckReportsNilForAFreshlyStoredCompliantReading
    check_behavior_test.go:266: Check of a fresh compliant reading returned <nil>, want nil
--- FAIL: TestCheckReportsNilForAFreshlyStoredCompliantReading (0.01s)
=== RUN   TestCheckReportsNothingForEveryCompliantPointOfTheBoards
    check_behavior_test.go:298: CheckDaily(ST-AIR01, PM25) returned <nil>; CodeOf says ""
    check_behavior_test.go:298: CheckDaily(ST-AIR02, PM25) returned <nil>; CodeOf says ""
    check_behavior_test.go:298: CheckDaily(ST-WAT01, CODMN) returned <nil>; CodeOf says ""
    check_behavior_test.go:298: CheckDaily(ST-WAT02, CODMN) returned <nil>; CodeOf says ""
    check_behavior_test.go:298: CheckDaily(ST-SOL01, PBSOIL) returned <nil>; CodeOf says ""
--- FAIL: TestCheckReportsNothingForEveryCompliantPointOfTheBoards (0.01s)
FAIL
FAIL	ecoday/internal/monitor	0.356s
FAIL

```

stderr：

```text
warning: internal/monitor/check_behavior_test.go has type 100755, expected 100644
warning: internal/monitor/check_behavior_test.go has type 100755, expected 100644

```

## 通过条件

通过标准：
1. 定向复现命令在修复后全部通过：go test ./internal/monitor/ -run TestCheckReports -count=1 -v
2. 全量回归通过：go test ./... -count=1（本仓库全量可跑，未做范围收敛）
3. linux/amd64 下 go build ./...、go vet ./... 与 go test ./... 均通过
4. 仓库自带的 Dockerfile 仍可 docker build --target runtime 成功并 docker run 起来
5. 断言的是公开行为：九个达标小时的 Check 返回 nil、返回值与 nil 比较为真、八个超标小时返回 LimitExceeded 且带 code 与 detail、湿地公园全天 24 个达标小时无一失败、全天 199 条里失败条数等于超标清单的 39 条、六组达标日均的 CheckDaily 返回 nil、三组超标日均返回 LimitExceeded、CheckDaily 的结论与 Daily 的 Compliant 字段逐组一致，以及读数不存在与指标无限值两条边界
6. 不得通过修改或跳过测试、放宽断言使结果变绿
7. 不得把 standard.Violation 的返回类型改成 error 来绕过——它返回 *errs.Coded 是有意的，调用方要能直接读上面的 Code；本仓库其它地方也依赖这个类型

# go_calc

외부 의존성 없는 Go 계산기 MCP 서버 (Streamable HTTP, 기본 `127.0.0.1:9908`).

## 빌드 / 실행
```
go build -o go_calc.exe .
./go_calc.exe                    # http://127.0.0.1:9908/mcp
./go_calc.exe -p 9000                # 포트 지정
./go_calc.exe -host 0.0.0.0 -p 9000  # 외부 접근 허용 (주의)
```

이미 같은 포트를 사용 중이면 (예: 다른 go_calc 실행 중) 메시지 없이 종료 코드 0으로 조용히 종료합니다.

## 셸에서 바로 계산 (CLI 모드)
```
./go_calc.exe "1+2*3" "sqrt(2)"      # 인자가 있으면 계산 후 종료
./go_calc.exe -deg "sin(30)"         # 도 단위 삼각함수
./go_calc.exe -digits 17 "pi"        # 유효숫자 자릿수(1~17, 기본 15)
./go_calc.exe -- "-2^2"              # '-'로 시작하는 식은 -- 뒤에
echo "pi*2" | ./go_calc.exe -        # 표준입력에서 줄 단위로
```
오류 시 stderr 출력, 종료 코드 1.

## Claude Code 등록
```
claude mcp add --transport http calc http://localhost:9908/mcp
```

## 도구: `calc`
- `expressions`: 문자열 배열 (여러 식 한 번에 계산, 결과는 줄 단위)
- `deg`: true면 삼각함수를 도(degree) 단위로
- `digits`: 유효숫자 1~17 (기본 15)

## 정밀도
- 정수 리터럴과 `+ - * / % ^ ! fact abs pow min max`만으로 된 식은 `math/big`으로 **정확한 정수** 계산
  (예: `fact(25)` → `15511210043330985984000000`, 결과 4096비트 초과 시 float로 전환)
- 그 외는 float64 (유효숫자 약 15~17자리), `digits`로 표시 자릿수 지정
- 덧셈/뺄셈 상쇄 오차와 삼각함수 영점 오차는 피연산자 크기 대비 상대 기준으로 0 처리
  (`sin(pi)` → 0, `0.1+0.2-0.3` → 0, 단 `1e-15` 같은 정상 값은 유지)

연산자: `+ - * / % ^ ! ( )` (`!`는 후위 팩토리얼: `10!`, `(2+3)!`, `-3!` = -6, `2^3!` = 64)
함수: `sin cos tan asin acos atan atan2 sinh cosh tanh asinh acosh atanh sqrt cbrt ln log(x[,base]) log10 log2 exp pow abs floor ceil round trunc sign min max hypot fact rad deg`
상수: `pi e tau phi inf`

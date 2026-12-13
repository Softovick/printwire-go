# printwire-go

**English:** [README.md](README.md) · **Русский**

Go-набор для драйверов принтеров. Первый драйвер — для мини-принтера
**MXW01 / FunPrint** (BLE-термопечать; также продаётся как C9, X1, X2, C17 и
другие клоны семейства V5X).

У этого принтера **нет COM-порта и системного драйвера**: он доступен только
как BLE GATT. Пакет `mxw01` работает с ним напрямую: автопоиск, статус,
батарея, версия прошивки, печать с проверкой контрольной суммы, UTF-8-текст,
изображения с дизерингом, 16-уровневый серый и раскладка этикеток.

[![Go Reference](https://pkg.go.dev/badge/github.com/softovick/printwire-go/mxw01.svg)](https://pkg.go.dev/github.com/softovick/printwire-go/mxw01)
[![CI](https://github.com/softovick/printwire-go/actions/workflows/ci.yml/badge.svg)](https://github.com/softovick/printwire-go/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

## Принтер

<p align="center">
  <img src="assets/mxw01-ru.svg" alt="Стилизованный MXW01 BLE-термопринтер" width="640">
</p>

Проверенный экземпляр — **MXW01 / FunPrint** с BLE. Это клоны без единого
производителя и официальной страницы; экземпляр для тестов куплен по
[этому объявлению на Ozon](https://www.ozon.ru/product/mini-printer-5086709327-termotransfernyy-monohromnyy-5538669832/).
Иллюстрация обезличенная, не фото продавца.

## Документация

- [Архитектура и добавление драйверов/транспортов](docs/ru/architecture.md)
- [Протокол MXW01](docs/ru/protocol-mxw01.md)
- [Руководство по печати: текст, изображения, бумага, этикетки](docs/ru/printing.md)
- Справка API: <https://pkg.go.dev/github.com/softovick/printwire-go/mxw01>

## Структура репозитория

```text
mxw01/          первый драйвер: MXW01 / FunPrint по BLE
cmd/printwire/  CLI
examples/       примеры текста и этикеток
```

Будущие модели принтеров и транспорты COM/USB добавляются соседними
пакетами; имя модуля и CLI при этом не меняется.

## Возможности

- Автопоиск по имени, MAC-адресу, рекламируемому сервису `AF30` или известным
  именам семейства MXW01.
- Статус: состояние, питание, температура головки, код ошибки, наличие бумаги.
- Процент батареи (`AB`; не путать с просадкой питания в статусе).
- Версия прошивки и тип принтера.
- Интенсивность печати (не выше `0xC0`), отмена, подача бумаги, keepalive.
- Завершение печати проверяется по CRC-8, который принтер возвращает в
  уведомлении `AA`; обрезанная передача не считается успешной.
- UTF-8-текст со встроенным шрифтом Go (латиница, греческий, кириллица),
  переносом, выравниванием, псевдожирным и вертикальным центрированием на
  этикетке.
- PNG, JPEG и GIF: contain/crop/stretch, поворот, инверсия, порог,
  дизеринг Floyd–Steinberg или Atkinson, опциональный 4bpp 16-уровневый серый.
- Пресеты рулонов и вырубных этикеток, включая узкие 40/30 мм.
- Windows, Linux и macOS через [`tinygo.org/x/bluetooth`](https://github.com/tinygo-org/bluetooth).

Проверено на MXW01 с прошивкой `1.9.3.1.2`.

## Установка

```bash
go get github.com/softovick/printwire-go/mxw01@latest
```

Нужен Go 1.25+.

## Быстрый старт

```go
package main

import (
    "fmt"
    "log"
    "time"

    "github.com/softovick/printwire-go/mxw01"
)

func main() {
    p, err := mxw01.Open("", 20*time.Second) // первый найденный MXW01
    if err != nil {
        log.Fatal(err)
    }
    defer p.Close()

    st, err := p.Status()
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("%s, %d C, paper=%v\n", st.State, st.Temperature, st.Paper)
    if err := st.Err(); err != nil {
        log.Fatal(err)
    }

    job := mxw01.DefaultJob(mxw01.Roll58)
    err = p.PrintText("Hello from Go!\nПривет, MXW01!",
        mxw01.TextOptions{SizePt: 14, Align: mxw01.AlignCenter}, job)
    if err != nil {
        log.Fatal(err)
    }
}
```

### Изображения

```go
opt := mxw01.ImageOptions{
    Dither: mxw01.DitherFloydSteinberg,
    Fit:    mxw01.FitContain,
    Rotate: 0,
}
err := p.PrintImageFile("photo.png", opt, mxw01.DefaultJob(mxw01.Roll58))
```

`ImageOptions{Gray: true}` включает родной 16-уровневый 4bpp-режим принтера.
Для логотипов и QR лучше `DitherNone` с явным `Threshold`.

### Этикетки

```go
paper := mxw01.Label50x30
job := mxw01.DefaultJob(paper)
if err := p.Calibrate(); err != nil { // один раз на рулон с зазорами
    return err
}
err := p.PrintLabels(3, job, func(i int) (*mxw01.Bitmap, error) {
    return mxw01.RenderText(fmt.Sprintf("Label %d", i+1),
        mxw01.TextOptions{SizePt: 12, Align: mxw01.AlignCenter}, paper)
})
```

Этикетки используют датчик зазора принтера. Запустите `Calibrate` один раз на
рулон: он отправляет `B2`, обучает шаг этикеток и `A3`, позиционируя к первому
зазору. Печать идёт режимом `0x03`; принтер останавливается на каждом зазоре.
Для одной этикетки используйте `PrintLabel`.

## CLI

```bash
go install github.com/softovick/printwire-go/cmd/printwire@latest

printwire scan
printwire status
printwire battery
printwire version
printwire calibrate
printwire text -paper label50x30 -size 12 -align center "Привет!"
printwire image -paper roll58 -dither floyd photo.png
printwire image -gray -fit cover poster.jpg
printwire feed -mm 20
printwire keepalive -interval 5m
```

Общие флаги: `-addr` (имя или MAC) и `-timeout` (таймаут скана).
Полный список: `printwire help`.

## Пресеты бумаги

| Пресет | Носитель | Ширина печати | Высота этикетки | Зазор |
|---|---|---:|---:|---:|
| `Roll58` | рулон 58 мм | 384 точки (48 мм) | — | — |
| `Roll50` | рулон 50 мм | 384 точки (48 мм) | — | — |
| `Roll40` | рулон 40 мм | 320 точек | — | — |
| `Roll30` | рулон 30 мм | 240 точек | — | — |
| `Label50x30` | этикетки 50 × 30 мм | 384 точки | 240 | 16 |
| `Label40x30` | этикетки 40 × 30 мм | 320 точек | 240 | 16 |
| `Label30x20` | этикетки 30 × 20 мм | 240 точек | 160 | 16 |

Головка фиксирована на 384 точки (8 точек/мм, 203 dpi). Узкие носители
центрируются с белыми полями. Свои форматы описываются через `Paper`.

## Протокол

| Параметр | Значение |
|---|---|
| Рекламируемый сервис | `AF30` |
| GATT-сервис | `AE30` |
| Управление | `AE01`, write without response |
| Уведомления | `AE02`, notify |
| Данные изображения | `AE03`, write without response |
| Кадр | `22 21 cmd 00 len_le payload crc8 tail` (`ff` управление, `00` печать) |
| CRC | полином `0x07`, init `0`, без отражения |
| Растр | 1bpp 48 байт/строку, LSB первый; 4bpp 192 байта/строку, старший ниббл первый |
| Разрешение | 8 точек/мм |

Последовательность печати: `A9` (строки, `0x30`, режим) → растр в `AE03` →
`AD` flush → `AA` завершение. Режим `0x00` — обычный 1bpp (используется
здесь), `0x01` оставляет удлинённый хвост на прошивке `1.9.3.1.2`, `0x02` —
4bpp серый, `0x03` — этикетка с зазором. Команды печати используют хвост
`00`. Payload `AA`:
`00 <crc8(растра)> <crc8(растра)>`; драйвер сравнивает его с отправленным.

Статус индексируется по кадру, а не по payload: состояние `[6]`, питание
`[9]`, температура `[10]`, флаг ошибки `[12]`, бумага `[15]` (индексы payload
`0,3,4,6,9`). Пустой рулон может оставить флаг ошибки нулевым, при этом
принтер принимает и подтверждает весь растр, поэтому бумага проверяется
первой.

## Аппаратные замечания

- Сначала закройте **FunPrint** на телефоне: принтер принимает одно
  подключение и не виден, пока телефон подключён.
- Не сопрягайте и не добавляйте его как принтер Windows. COM-порта нет;
  подключение идёт через BLE, как в этом пакете.
- Принтер засыпает примерно через десять минут **без подключения**. Скан его
  не будит; только кнопка. `KeepAlive` сбрасывает таймер.
- Значение питания в статусе — не процент заряда: оно проседает под нагрузкой.
  Для `AB` используйте `Battery()`.
- Интенсивность выше `0xC0` отклоняется ради ресурса головки. Драйвер также
  останавливается при 45 °C.
- Подача реализована пустыми строками растра (8 точек/мм) — точно и без
  грубой единицы `A3` у принтера.

## Разработка

```bash
gofmt -l .
go vet ./...
go test ./...
```

Тесты покрывают кадры, CRC, разбор статуса, упаковку битмапа, раскладку
UTF-8/кириллицы, дизеринг, упаковку 4bpp и пресеты бумаги. Аппаратные тесты
намеренно не входят в CI, потому что расходуют бумагу.

## Лицензия

MIT. Встроенный шрифт Go распространяется по собственной BSD-лицензии; см.
пакет `golang.org/x/image/font/gofont` и
<https://blog.golang.org/go-fonts>.

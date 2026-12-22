## upgrade_script

Type: string

Description (RU): UpgradeScript - скрипт, запускаемый для обновления системы после команды vmc.upgrade!.

Description (EN): UpgradeScript - a script run to update the system after the vmc.upgrade command!

Example: sudo -u vmc git -C /home/vmc/vender-distr/ pull && sudo -u vmc -i /home/vmc/vender-distr/script/build && rsync -av /home/vmc/vender-distr/build/vender /home/vmc/ && logger upgrade complete. run reload triger

## script_if_broken

Type: string

Description (EN): ScriptIfBroken is executed when the system is broken

## error_folder

Type: string

Description (EN): ErrorFolder where error logs are stored

## broken_file

Type: string

Description (EN): BrokenFile for broken state logging

## inventory

Type: inventory.Inventory

Description (EN): Inventory configuration for stock management

## inventory.stock_file

Type: string

Description (RU): Файл для хранения инвентаря. В нем хранится количество каждого склада в виде int32 (для возможности сохранения в CMOS). Код склада соответствует позиции в файле.

Example: если у вас 3 склада, то в файле будет 12 байт. Первые 4 байта - количество первого склада, следующие 4 байта - количество второго склада, и т.д.

## inventory.stock

Type: []inventory.Stock

Description (RU): список бункеров. название склада и код одинаковые. название ингридиента. должно соответствовать названию в блоке ингридиентов. нужно для связи склада и ингридиента. пока движок не переделан - это уникальное значение

## inventory.ingredient

Type: []inventory.Ingredient

Description (RU): список ингридиентов. название ингридиента должно быть уникальным. нужно для связи склада и ингридиента. пока движок не переделан - это уникальное значение

## money

Type: config_global.MoneyStruct

Description (RU): настройки для валидаторов

Description (EN): Money configuration for payment settings

## money.scale

Type: int

Description (RU): десятичная точка.

## money.credit_max

Type: int

Description (RU): максимальный кредит. сумма после которой аппарат откажется принимать деньги.

## money.minimal_bill

Type: int

Description (RU): минимальная купюра. сумма, меньше которой аппарат не будет принимать деньги.

## money.maximum_bill

Type: int

Description (RU): максимальная купюра. сумма, больше которой аппарат не будет принимать деньги.

## hardware

Type: config_global.HardwareStruct

Description (RU): Конфигурация для аппаратной части

Description (EN): Hardware configuration for devices

## hardware.device

Type: []config_global.DeviceConfig

Description (RU): список устройств.

## hardware.evend

Type: evend_config.Config

## hardware.evend.espresso

Type: evend_config.EspressoStruct

Description (RU): блок управления эспрессо.

Description (EN): Espresso control block.

## hardware.evend.espresso.timeout_sec

Type: int

## hardware.evend.valve

Type: evend_config.ValveStruct

Description (RU): блок управления клапанами.

Description (EN): Valve control block.

## hardware.evend.valve.temperature_hot

Type: int

## hardware.display

Type: config_global.DisplayStruct

Description (RU): графический дисплей.

Description (EN): graphical display.

## hardware.display.framebuffer

Type: string

Description (RU): путь к фреймбуферу для графического дисплея.

Description (EN): path to framebuffer for graphical display.

## hardware.hd44780

Type: config_global.HD44780Struct

Description (RU): Конфигурация для LCD 16х2 дисплея HD44780

Description (EN): Configuration for LCD 16x2 HD44780 display

## hardware.hd44780.enable

Type: bool

Description (RU): включить поддержку HD44780 дисплея.

## hardware.hd44780.pin_chip

Type: string

Description (RU): путь к gpiochip для управления пинами дисплея. Если в pinmap указан только номер пина (без префикса чипа), используется этот gpiochip.

## hardware.hd44780.pinmap

Type: hd44780.PinMap

Description (RU): распиновка для четырех битного подключения дисплея. RS, RW, E, D4, D5, D6, D7. Каждое значение — номер пина на gpiochip из pin_chip ("13") или ссылка на любой gpiochip в формате "/dev/gpiochipN:номер" ("/dev/gpiochip1:5"). Пины дисплея могут находиться на разных gpiochip.

## hardware.hd44780.pinmap.rs

Type: string

## hardware.hd44780.pinmap.rw

Type: string

## hardware.hd44780.pinmap.e

Type: string

## hardware.hd44780.pinmap.d4

Type: string

## hardware.hd44780.pinmap.d5

Type: string

## hardware.hd44780.pinmap.d6

Type: string

## hardware.hd44780.pinmap.d7

Type: string

## hardware.hd44780.width

Type: int

Description (RU): ширина дисплея в символах.

## hardware.hd44780.blink

Type: bool

Description (RU): мигание курсора.

## hardware.hd44780.cursor

Type: bool

Description (RU): отображение курсора.

## hardware.hd44780.scroll_delay

Type: int

Description (RU): задержка при прокрутке текста в миллисекундах.

## hardware.iodin_path

Type: string

## hardware.input

Type: config_global.InputStruct

Description (RU): Конфигурация для устройств ввода.

## hardware.input.evend_keyboard

Type: config_global.EvendKeyboardStruct

## hardware.input.evend_keyboard.enable

Type: bool

## hardware.input.service_key

Type: string

## hardware.mdb

Type: mdb_config.Config

Description (RU): Конфигурация для MDB шины.

Description (EN): Configuration for MDB bus.

## hardware.mdb.bill

Type: mdb_config.BillStruct

Description (RU): Конфигурация для купюроприемника.

## hardware.mdb.bill.scaling_factor

Type: int

## hardware.mdb.coin

Type: mdb_config.CoinStruct

Description (RU): Конфигурация для монетоприемника.

## hardware.mdb.coin.dispense_strategy

Type: int

Description (RU): Стратегия выдачи сдачи. 0 = равномерная выдача (стараемся держать одинаковое количество монет в каждой тубе), 1 = сначала полная трубка (если туба полная то выдаем из нее. далее выдаем минимальным количеством монет), 2 = минимальное количество монет (выдаем минимальным количеством монет).

## hardware.mdb.log_debug

Type: bool

## hardware.mdb.uart_device

Type: string

## hardware.mdb.uart_driver

Type: string

## hardware.mega

Type: config_global.MegaStruct

Description (RU): Конфигурация для устройства шлюза. одноплатник не умеет работать с 9 битным UART. для работы с MDB устройствами нужен драйвер. драйвер сделал на Atmel 168 или 328. к драйверу подключена evend клавиатура по i2c и mdb шина. общение с драйверов идет поверх SPI.

## hardware.mega.log_debug

Type: bool

Description (RU): логирование отладочной информации от драйвера Mega. может быть полезно для диагностики проблем с MDB устройствами и клавиатурой evend.

## hardware.mega.spi

Type: string

## hardware.mega.spi_speed

Type: string

Description (RU): скорость SPI соединения с драйвером Mega.

## hardware.mega.pin_chip

Type: string

Description (RU): gpiochip для прерывания от меги (когда приходит событие от MDB устройства или клавиатуры evend).

## hardware.mega.pin

Type: string

Description (RU): номер пина на gpiochip для прерывания от меги.

## tele

Type: tele_config.Config

Description (EN): Persist        PersistStruct          `hcl:"persist,block"` Tele configuration for telemetry

## tele.enable

Type: bool

## tele.vm_id

Type: int

## tele.log_debug

Type: bool

## tele.keepalive_sec

Type: int

## tele.ping_timeout_sec

Type: int

## tele.mqtt_broker

Type: string

## tele.mqtt_log_debug

Type: bool

## tele.mqtt_password

Type: string

## tele.store_path

Type: string

## tele.network_restart_timeout_sec

Type: int

## tele.network_restart_script

Type: string

## ui

Type: ui_config.Config

Description (EN): UI_config for user interface settings

## ui.log_debug

Type: bool

## ui.front

Type: ui_config.FrontStruct

## ui.front.msg_menu_error

Type: string

Description (RU): Сообщение об ошибке при выборе пункта меню. Например, при недоступности пункта меню (если мало ингредиентов).

## ui.front.msg_wait

Type: string

Description (RU): Сообщение при приготовлении напитка.

## ui.front.msg_water_temp

Type: string

Description (RU): Сообщение при невалидной температуре воды. Например, если вода слишком холодная или слишком горячая для приготовления напитка.

## ui.front.msg_menu_code_empty

Type: string

Description (RU): Сообщение если не указали код напитка.

## ui.front.msg_menu_code_invalid

Type: string

Description (RU): Сообщение при невалидном коде меню. такого кода нет.

## ui.front.msg_menu_insufficient_credit_l1

Type: string

Description (RU): Сообщение при недостаточном кредите для выбранного напитка. первая строка.

Example: "мало денег" или "not enough credit"

## ui.front.msg_menu_insufficient_credit_l2

Type: string

Description (RU): Сообщение при недостаточном кредите для выбранного напитка. вторая строка.

Example: "дали: 10 нужно: 25"

## ui.front.msg_menu_not_available

Type: string

Description (RU): Сообщение при недоступности выбранного напитка. мало ингредиентов или напиток отключен.

Example: "не доступен. Выберите другой, или вернем деньги."

## ui.front.msg_cream

Type: string

Description (RU): Сообщение для опции "сливки" в меню напитков.

Example: "сливки" или "cream"

## ui.front.msg_sugar

Type: string

Description (RU): Сообщение для опции "сахар" в меню напитков.

Example: "сахар" или "sugar"

## ui.front.msg_credit

Type: string

Description (RU): Сообщение для отображения текущего кредита пользователя.

Example: "Кредит: 25" или "Credit: 25"

## ui.front.msg_input_code

Type: string

Description (RU): Сообщение для отображения введенного пользователем кода напитка.

Example: "Код: 123" или "Code: 123"

## ui.front.msg_price

Type: string

Description (RU): Сообщение для отображения цены выбранного напитка.

Example: "Цена: 25р." или "Price: 25"

## ui.front.msg_remote_pay

Type: string

Description (RU): Сообщение для отображения информации о удаленной оплате, например при оплате по QR коду.

Example: "QR " или "QR "

## ui.front.msg_remote_pay_request

Type: string

Description (RU): Сообщение при отправке запроса на удаленную оплату, например при оплате по QR коду.

Example: "запрос QR кода" или "QR request sent"

## ui.front.msg_remote_pay_reject

Type: string

Description (RU): Сообщение при отказе банка в удаленной оплате, например при оплате по QR коду.

Example: "Банк послал :(" или "Bank refused :("

## ui.front.msg_no_network

Type: string

Description (RU): Сообщение при отсутствии сети для удаленной оплаты.

Example: "нет связи :(" или "No network :("

## ui.front.reset_sec

Type: int

Description (RU): Время в секундах, через которое будет сбрасываться введенный код напитка, кредит и тюнинг сахара и сливок. отображение вернется к экрану ожидания.

## ui.front.pic_QR_pay_error

Type: string

Description (RU): Путь до картинки c ошибкой при оплате по QR коду.

Example: "/home/vmc/pic-qrerror"

## ui.front.pic_pay_reject

Type: string

Description (RU): Путь до картинки c ошибкой при отказе оплаты по QR коду.

Example: "/home/vmc/pic-pay-reject"

## ui.front.light_sheduler

Type: string

Description (RU): Расписание включения витрины. Например, "(* 06:00-23:00)" - включать подсветку каждый день с 6 утра до 11 вечера.

## ui.service

Type: ui_config.ServiceStruct

## ui.service.reset_sec

Type: int

Description (RU): Время в секундах, через которое будет сделан выход из сервисного меню.

## ui.service.test

Type: []ui_config.TestsStruct

Description (RU): Сценарии для тестов в сервисном меню. указывается имя теста и список действий для выполнения.

## sound

Type: sound_config.Config

Description (RU): Конфигурация для звука

Description (EN): Sound configuration for audio settings

## sound.disabled

Type: bool

## sound.default_volume

Type: int16

## sound.folder

Type: string

## sound.keyBeep

Type: string

## sound.moneyIn

Type: string

## sound.tts_exec

Type: []string

## sound.sample_rate

Type: int

## watchdog

Type: watchdog_config.Config

Description (RU): Конфигурация для системы наблюдения за сервисом. Если стророжевую собаку не кормить то сервис будет перезапущен.

## watchdog.disabled

Type: bool

## watchdog.folder

Type: string

## engine

Type: engine_config.Config

Description (RU): Конфигурация для движка. В ней описано как готовить напитки, какие вложенные сценарии использовать и т.д.

## engine.alias

Type: []engine_config.Alias

Description (RU): список псевдонимов. псевдоним соджержит имя сценарий и может содержать сценарии действий при ошибках. при вызове псевдонима выполняется сценарий действий. если при выполнении возникает ошибка, то выполняется сценарий действий для этой ошибки. если сценария для этой ошибки нет, то выполнение псевдонима прерывается и ошибка возвращается в вызывающий код. сценарии действий если произошла ошибка. Ключ - регулярное выражение кода ошибки ( '\' надо экранировать ). на каждую ошибку свой сценарий. не допускается пересечение регулярных выражений для разных ошибок.

Example: onError "3[78]" { scenario = "error_scenario" } - при ошибках с кодами 37,38 будет выполняться сценарий "error_scenario". onError "\\d+" { scenario = "error_scenario" } - для любой ошибки.

## engine.on_boot

Type: []string

Description (RU): список действий при загрузке системы.

Example: on_boot = ["text_boot sleep(2s)", "evend.cup.ensure", "evend.valve.set_temp_hot_config " ]

## engine.first_init

Type: []string

Description (RU): список действий при первоначальной загрузке системы. проверяет папку Watchdog. если папки нет, то выполняет эти действия. после выполнения создает папку. если папка есть, то эти действия не выполняются.

Example: first_init = ["text_first_init evend.cup.ensure", "evend.valve.set_temp_hot_config " ]

## engine.on_menu_error

Type: []string

Description (EN): Deprecated:

## engine.on_service_begin

Type: []string

Description (RU): список действий при входе в сервисное меню.

Example: on_service_begin = [ " evend.valve.set_temp_hot(0) ", " evend.cup.light_off " ]

## engine.on_service_end

Type: []string

Description (RU): список действий при выходе из сервисного меню.

Example: on_service_end = [ " evend.valve.set_temp_hot_config " ]

## engine.on_front_begin

Type: []string

Description (RU): список действий при начале ожидания действий от клиента. выполняется поле окончания приготовления и после timeout UI.

Example: on_front_begin = ["text_reklama picture(/home/vmc/pic-coffe) evend.valve.set_temp_hot_config evend.cup.light_on_schedule ", ]

## engine.on_broken

Type: []string

Description (RU): список действий если произошла ошибка.

Example: on_broken = ["text_broken picture(/home/vmc/pic-broken) picture(/home/vmc/pic-broken) money.abort evend.cup.light_off play(broken.mp3) " ]

## engine.on_shutdown

Type: []string

Description (RU): список при выходе из программы.

Example: on_shutdown = [ "text_poweroff picture(/home/vmc/pic-broken) money.abort evend.cup.light_off evend.valve.set_temp_hot(0) " ]

## engine.profile

Type: engine_config.ProfileStruct

## engine.profile.regexp

Type: string

## engine.profile.min_us

Type: int

## engine.profile.log_format

Type: string

## engine.menu

Type: menu_config.XXX_MenuStruct

Description (RU): список меню.

## engine.menu.item

Type: []menu_config.MenuItem


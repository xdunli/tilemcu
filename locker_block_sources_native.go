//go:build !js

package main

const tileLockerHeader = `#ifndef TILE_LOCKER_H
#define TILE_LOCKER_H

/* 双线脉冲锁控一步状态机：
 * state 0=空闲，1..6=六步脉冲循环，7=锁定复位并等待 5s 后回到 0。 */
void tile_locker_step(const char *dir_pin, const char *pulse_pin, const char *door_pin, void *state);

#endif
`

const tileLockerSource = `#include "tile_locker.h"
#include "tile_hal.h"

void tile_locker_step(const char *dir_pin, const char *pulse_pin, const char *door_pin, void *state)
{
    int *st = (int *)state;
    int s;
    if (!st || !dir_pin || !pulse_pin) return;
    s = *st;
    if (s == 0) return;
    if (s >= 1 && s <= 6) {
        if (door_pin && door_pin[0] && tile_gpio_read(door_pin)) {
            *st = 7;
            return;
        }
        switch (s) {
        case 1:
            tile_gpio_write(dir_pin, 1);
            tile_gpio_write(pulse_pin, 1);
            tile_delay_ms(150);
            tile_gpio_write(pulse_pin, 0);
            tile_delay_ms(150);
            *st = 2;
            break;
        case 2:
            tile_gpio_write(dir_pin, 0);
            tile_gpio_write(pulse_pin, 1);
            tile_delay_ms(150);
            tile_gpio_write(pulse_pin, 0);
            tile_delay_ms(150);
            *st = 3;
            break;
        case 3:
            tile_gpio_write(dir_pin, 1);
            tile_gpio_write(pulse_pin, 1);
            tile_delay_ms(150);
            tile_gpio_write(pulse_pin, 0);
            tile_delay_ms(150);
            *st = 4;
            break;
        case 4:
            tile_gpio_write(dir_pin, 0);
            tile_gpio_write(pulse_pin, 0);
            tile_delay_ms(300);
            *st = 5;
            break;
        case 5:
            tile_gpio_write(dir_pin, 1);
            tile_gpio_write(pulse_pin, 0);
            tile_delay_ms(300);
            *st = 6;
            break;
        case 6:
            tile_gpio_write(dir_pin, 0);
            tile_gpio_write(pulse_pin, 0);
            tile_delay_ms(300);
            *st = 1;
            break;
        default:
            break;
        }
    } else if (s == 7) {
        tile_gpio_write(dir_pin, 1);
        tile_gpio_write(pulse_pin, 0);
        tile_delay_ms(5000);
        *st = 0;
    }
}
`

<script setup>
import { darkTheme, setDarkTheme } from '@/stores/theme'
</script>

<template>
  <div class="processing-default">
    <div>
      <div class="title title-2 title-noblock">Браузер</div>
      <div class="block">
        <div class="title title-3">Уведомления</div>
        <div class="paragraph">
          <div class="form2-row">
            <div class="form2-checkbox">
              <input
                class="switcher"
                design-for="DesID15adee8c0cc21000"
                id="settings_notifications_native"
                type="checkbox"
              />
              <div class="switcher" design-for="DesID15adee8c0cc21000"></div>
              <label for="settings_notifications_native">Использовать браузерные уведомления</label>
            </div>
            <div class="form2-note">
              Пока сайт находится в фоне, вы будете получать браузерные уведомления, чтобы не
              пропустить ничего важного.
            </div>
          </div>
          <div class="form2-row">
            <div class="form2-checkbox">
              <input
                class="switcher"
                design-for="DesID15adee8c0cc21001"
                id="settings_notifications_sound"
                type="checkbox"
              />
              <div class="switcher" design-for="DesID15adee8c0cc21001"></div>
              <label for="settings_notifications_sound">Включить звуки уведомлений</label>
            </div>
          </div>
        </div>
        <div class="title title-4">Категории уведомлений</div>
        <div class="paragraph">
          <div class="form2-row">
            <div class="form2-checkbox">
              <input
                class="switcher"
                design-for="DesID15adee8c0cc21002"
                id="settings_notifications_category_0"
                type="checkbox"
              />
              <div class="switcher" design-for="DesID15adee8c0cc21002"></div>
              <label for="settings_notifications_category_0">Приглашения в матчи</label>
            </div>
          </div>
          <div class="form2-row">
            <div class="form2-checkbox">
              <input
                class="switcher"
                design-for="DesID15adee8c0cc21003"
                id="settings_notifications_category_1"
                type="checkbox"
              />
              <div class="switcher" design-for="DesID15adee8c0cc21003"></div>
              <label for="settings_notifications_category_1">Заявки в друзья</label>
            </div>
          </div>
        </div>
      </div>
      <div class="block block-notrimcontent">
        <div class="title title-3">Тестирование</div>
        <div class="paragraph">
          <div class="form2-row">
            <div class="form2-checkbox theme-control">
              <input
                id="settings_beta_darktheme"
                class="switcher"
                type="checkbox"
                :checked="darkTheme"
                @change="setDarkTheme($event.target.checked)"
              />
              <div class="switcher" aria-hidden="true"></div>
              <label for="settings_beta_darktheme">Использовать тёмную тему</label>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.theme-control {
  position: relative;
}
.theme-control input.switcher {
  position: absolute;
  z-index: 1;
  display: block;
  width: 50px;
  height: 25px;
  margin: 0;
  opacity: 0;
  cursor: pointer;
}
.theme-control input.switcher:focus-visible + div.switcher {
  outline: 2px solid var(--color-border-focus);
  outline-offset: 2px;
}
</style>

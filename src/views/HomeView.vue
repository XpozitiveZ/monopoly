<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { auth } from '@/stores/auth'

import screenshotUrl from '@/assets/images/screenshot.png'
const gameEntryPath = computed(() => (auth.user ? '/games' : '/reg'))

</script>

<template>
  <main class="index">
    <section class="index-bigboard">
      <div class="widther">
        <div class="index-bigboard-top">
          <div class="index-bigboard-top-title">Приглашаем в Монополию.</div>
          <div class="index-bigboard-top-text">
            Это отличное место, чтобы поиграть с друзьями в легендарную настольную игру.
          </div>
        </div>
        <div class="index-bigboard-action">
          <RouterLink :to="gameEntryPath" class="btn btn-white">Начать игру</RouterLink>
        </div>
        <div class="index-bigboard-picture">
          <picture>
            <source :srcset="screenshotUrl" type="image/png" />
            <img :src="screenshotUrl" alt="Игровое поле Монополии" />
          </picture>
        </div>
      </div>
    </section>

    <div class="index-break"></div>
    <h2 class="index-title">Почему вам понравится играть у нас?</h2>
    <section class="widther index-features" aria-label="Преимущества игры">
      <article class="index-features-one">
        <div class="index-features-one-image" data-image="okay" aria-hidden="true"></div>
        <div class="index-features-one-text">
          <h4>Это бесплатно!</h4>
          <div v-if="auth.user">Начните играть — никаких подписок и платежей.</div>
          <div v-else>Просто <RouterLink to="/reg">создайте аккаунт</RouterLink> и начните играть — никаких подписок и платежей.</div>
        </div>
      </article>

      <article class="index-features-one">
        <div class="index-features-one-image" data-image="dices" aria-hidden="true"></div>
        <div class="index-features-one-text">
          <h4>Множество режимов</h4>
          <div>Мы создали множество режимов с уникальными механиками, в которых вы всегда испытаете что-то новое.</div>
          <div>А классические правила были улучшены, чтобы было интереснее играть в онлайне.</div>
        </div>
      </article>


      <article class="index-features-one">
        <div class="index-features-one-image" data-image="cup" aria-hidden="true"></div>
        <div class="index-features-one-text">
          <h4>Соревнования</h4>
          <div>Сыграйте в соревновательном режиме со случайными соперниками.</div>
        </div>
      </article>

      <article class="index-features-one">
        <div class="index-features-one-image" data-image="rating-positive" aria-hidden="true"></div>
        <div class="index-features-one-text">
          <h4>Новые друзья</h4>
          <div>Находите интересных вам игроков и добавляйте их в друзья. Общайтесь в личных сообщениях, обсуждая новые тактики — ну или делитесь новыми мемами.</div>
        </div>
      </article>


      <article class="index-features-one">
        <div class="index-features-one-image" data-image="delivery" aria-hidden="true"></div>
        <div class="index-features-one-text">
          <h4>Своя комната</h4>
          <div>Создайте комнату, выберите режим и количество игроков и соберите свою компанию.</div>
        </div>
      </article>

      <article class="index-features-one">
        <div class="index-features-one-image" data-image="planet" aria-hidden="true"></div>
        <div class="index-features-one-text">
          <h4>Играйте где угодно</h4>
          <div>Вы можете играть на любом устройстве, где есть браузер — хоть на компьютере из дома, хоть на телефоне, пока едете в метро.</div>
        </div>
      </article>
    </section>
    <div class="index-bottom">
      <RouterLink :to="gameEntryPath" class="btn btn-ok">Начать игру</RouterLink>
    </div>
  </main>
</template>

<style scoped>
.index-bigboard-picture picture {
  width: min(100%, 900px);
}
.index-bigboard-picture img {
  display: block;
  width: 100%;
  height: auto;
}
.index-features-one-image[data-image='okay'] {
  background-image: url('/src/assets/images/features/okay.svg');
}
.index-features-one-image[data-image='dices'] {
  background-image: url('/src/assets/images/features/dices.svg');
}
.index-features-one-image[data-image='rating-positive'] {
  background-image: url('/src/assets/images/features/rating-positive.svg');
}
.index-features-one-image[data-image='planet'] {
  background-image: url('/src/assets/images/features/planet.svg');
}
.index-features-one-image[data-image='cup'] {
  background-image: url('/src/assets/images/features/cup.svg');
}
.index-features-one-image[data-image='delivery'] {
  background-image: url('/src/assets/images/features/delivery.svg');
}
body[theme='dark'] .index-features-one-image[data-image='okay'] {
  background-image: url('@/assets/features/okay.dark.svg');
}
body[theme='dark'] .index-features-one-image[data-image='dices'] {
  background-image: url('@/assets/features/dices.dark.svg');
}
body[theme='dark'] .index-features-one-image[data-image='cup'] {
  background-image: url('@/assets/features/cup.dark.svg');
}
body[theme='dark'] .index-features-one-image[data-image='rating-positive'] {
  background-image: url('@/assets/features/rating-positive.dark.svg');
}
body[theme='dark'] .index-features-one-image[data-image='delivery'] {
  background-image: url('@/assets/features/delivery.dark.svg');
}
body[theme='dark'] .index-features-one-image[data-image='planet'] {
  background-image: url('@/assets/features/planet.dark.svg');
}
</style>

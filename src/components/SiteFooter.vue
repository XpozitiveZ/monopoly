<template>
  <footer class="footer">
    <div class="widther container footer-content">
      <section class="col-4 footer-left">
        <a class="footer-home" href="https://monopoly-one.com/" aria-label="Monopoly One — главная">
          <img class="footer-left-logo" src="/src/assets/images/logo_500_gray.png" alt="Monopoly One" />
        </a>
        <div class="paragraph">Монополия — бесплатная онлайн-игра.</div>
      </section>

      <section class="col-2">
        <h2 class="title title-4">Материалы</h2>
        <div v-for="link in resourceLinks" :key="link.label" class="paragraph">
          <a :href="link.href">{{ link.label }}</a>
        </div>
      </section>

      <section class="col-2 footer-secondary-links" aria-label="Дополнительные материалы">
        <h2 class="title title-4" aria-hidden="true">&nbsp;</h2>
        <div v-for="link in secondaryLinks" :key="link.label" class="paragraph">
          <a :href="link.href" :target="link.external ? '_blank' : undefined" :rel="link.external ? 'noopener noreferrer' : undefined">
            {{ link.label }}
          </a>
        </div>
      </section>

      <section class="col-4">
        <h2 class="title title-4">Соцсети</h2>
        <div class="paragraph footer-icons" aria-label="Социальные сети">
          <a href="https://m1.gg/discord" target="_blank" rel="noopener noreferrer" aria-label="Discord">
            <svg viewBox="0 0 47.615 36.513" aria-hidden="true"><path d="M40.334 3.058A39.046 39.046 0 0 0 30.511 0a28.417 28.417 0 0 0-1.258 2.588 36.407 36.407 0 0 0-10.887 0A27.72 27.72 0 0 0 17.092 0a38.916 38.916 0 0 0-9.83 3.065C1.045 12.372-.64 21.447.202 30.393c4.124 3.05 8.12 4.903 12.048 6.116a29.63 29.63 0 0 0 2.58-4.21 25.475 25.475 0 0 1-4.063-1.959c.34-.25.674-.512.996-.78 7.835 3.63 16.347 3.63 24.088 0 .326.268.66.53.997.78a25.41 25.41 0 0 1-4.071 1.963 29.5 29.5 0 0 0 2.58 4.21c3.932-1.213 7.932-3.066 12.055-6.12.99-10.371-1.689-19.363-7.078-27.335ZM15.898 24.89c-2.352 0-4.28-2.175-4.28-4.823 0-2.65 1.887-4.828 4.28-4.828 2.393 0 4.322 2.175 4.28 4.828.004 2.648-1.887 4.823-4.28 4.823Zm15.819 0c-2.352 0-4.28-2.175-4.28-4.823 0-2.65 1.887-4.828 4.28-4.828 2.393 0 4.322 2.175 4.28 4.828 0 2.648-1.887 4.823-4.28 4.823Z" class="_color _color-primary" style="--fill:#5865f2" /></svg>
          </a>
          <a href="https://t.me/mnpl_one" target="_blank" rel="noopener noreferrer" aria-label="Telegram">
            <svg viewBox="0 0 240.2 240.2" aria-hidden="true"><defs><linearGradient id="footer-telegram-gradient" x1="49.958%" x2="49.958%" y1="0%" y2="99.209%"><stop offset="0%" stop-color="#2AABEE" /><stop offset="100%" stop-color="#229ED9" /></linearGradient></defs><circle class="_color _color-primary" cx="120.1" cy="120.1" r="120.1" style="--fill:url(#footer-telegram-gradient)" /><path d="M54.3 118.8c35-15.2 58.3-25.3 70-30.2 33.3-13.9 40.3-16.3 44.8-16.4 1 0 3.2.2 4.7 1.4 1.2 1 1.5 2.3 1.7 3.3.2 1 .4 3.1.2 4.7-1.8 19-9.6 65.1-13.6 86.3-1.7 9-5 12-8.2 12.3-7 .6-12.3-4.6-19-9-10.6-6.9-16.5-11.2-26.8-18-11.9-7.8-4.2-12.1 2.6-19.1 1.8-1.8 32.5-29.8 33.1-32.3.1-.3.1-1.5-.6-2.1-.7-.6-1.7-.4-2.5-.2-1.1.2-17.9 11.4-50.6 33.5-4.8 3.3-9.1 4.9-13 4.8-4.3-.1-12.5-2.4-18.7-4.4-7.5-2.4-13.5-3.7-13-7.9.3-2.2 3.3-4.4 8.9-6.7Z" class="_color _color-secondary" style="--fill:#fff" /></svg>
          </a>
          <a href="https://vk.ru/monopolyone" target="_blank" rel="noopener noreferrer" aria-label="VK">
            <svg viewBox="0 0 48 48" aria-hidden="true"><path d="M0 23.04C0 12.179 0 6.748 3.374 3.374 6.748 0 12.18 0 23.04 0h1.92c10.861 0 16.292 0 19.666 3.374C48 6.748 48 12.18 48 23.04v1.92c0 10.861 0 16.292-3.374 19.666C41.252 48 35.82 48 24.96 48h-1.92c-10.861 0-16.292 0-19.666-3.374C0 41.252 0 35.82 0 24.96v-1.92Z" class="_color _color-primary" style="--fill:#07f" /><path d="M25.54 34.58c-10.94 0-17.18-7.5-17.44-19.98h5.48c.18 9.16 4.22 13.04 7.42 13.84V14.6h5.16v7.9c3.16-.34 6.48-3.94 7.6-7.9h5.16c-.86 4.88-4.46 8.48-7.02 9.96 2.56 1.2 6.66 4.34 8.22 10.02h-5.68c-1.22-3.8-4.26-6.74-8.28-7.14v7.14h-.62Z" class="_color _color-secondary" style="--fill:#fff" /></svg>
          </a>
        </div>
        <div class="paragraph">Подписывайтесь на Монополию в соцсетях, чтобы быть в курсе обновлений игры.</div>
      </section>
    </div>
  </footer>
</template>

<script setup>
const resourceLinks = [
  { label: 'Правила Сайта', href: 'https://monopoly-one.com/pages/rules' },
  { label: 'Как тут играть', href: 'https://monopoly-one.com/pages/how-to-play' },
  { label: 'О нарушениях', href: 'https://monopoly-one.com/pages/guidelines' },
]
const secondaryLinks = [
  { label: 'Документация', href: 'https://docs.mnpl.one/', external: true },
  { label: 'Статус Сайта', href: 'https://monopoly-one.com/health' },
]
</script>

<style scoped>
.footer-content {
  align-items: start;
  padding-top: 0;
  padding-bottom: 20px;
}

.footer-content > section {
  min-width: 0;
}

.footer-content .title.title-4 {
  margin: 15px 10px;
  font-size: 18px;
}

.footer-home {
  display: block;
  border: 0 !important;
}

.footer-left-logo {
  display: block;
  margin: 20px 0 15px;
  width: 100%;
  height: 75px;
  object-fit: contain;
  object-position: left center;
  filter: grayscale(1);
}

.footer-content section > .paragraph:not(.footer-icons) {
  margin: 8px 10px;
  font-size: 12px;
  line-height: 18px;
}

.footer-content section.footer-left > .paragraph:not(.footer-icons) {
  margin: 8px 0;
}

.footer-content .footer-icons {
  display: flex;
  align-items: center;
  margin-top: 18px;
  margin-bottom: 12px;
}

.footer-icons > a {
  display: inline-flex;
  align-items: center;
}

.footer-icons svg {
  display: block;
}

@media (max-width: 700px) {
  .footer-secondary-links {
    display: none;
  }
}
</style>

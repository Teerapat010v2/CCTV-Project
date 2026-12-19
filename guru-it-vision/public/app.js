'use strict';
/* ------------------------------------------------------------ start */
boot().then(() => { if (!state.me) renderLogin(); });

import { createRouter, createWebHashHistory } from 'vue-router';

export const appRoutes = [
  { path: '/players', name: 'players', component: () => import('./views/PlayersView.vue') },
  { path: '/shortlist', name: 'shortlist', component: () => import('./views/ShortlistView.vue') },
  { path: '/myplayer', name: 'myplayer', component: () => import('./views/MyPlayerView.vue') },
  { path: '/analysis', name: 'analysis', component: () => import('./views/AnalysisView.vue') },
  { path: '/bestxi', name: 'bestxi', component: () => import('./views/BestXIView.vue') },
  { path: '/staff', name: 'staff', component: () => import('./views/StaffView.vue') },
  { path: '/clubs', name: 'clubs', component: () => import('./views/ClubsView.vue') },
  { path: '/profile', name: 'profile', component: () => import('./views/ProfileView.vue') },
  { path: '/settings', name: 'settings', component: () => import('./views/SettingsView.vue') },
  { path: '/holiday', name: 'holiday', component: () => import('./views/HolidayView.vue') },
  { path: '/:pathMatch(.*)*', redirect: '/players' },
];

export const router = createRouter({
  history: createWebHashHistory(),
  routes: appRoutes,
});

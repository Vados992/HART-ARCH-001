// EAS File variables are available during the native build, never bundled as JS secrets.
module.exports = ({config}) => {
  const projectId = process.env.EXPO_PUBLIC_EAS_PROJECT_ID;
  const services = process.env.GOOGLE_SERVICES_JSON;
  if (projectId) config.extra = {...config.extra, eas: {projectId}};
  if (services) config.android = {...config.android, googleServicesFile: services};
  return config;
};

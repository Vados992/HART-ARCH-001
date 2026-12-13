import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  ActivityIndicator, Alert, Button, SafeAreaView, ScrollView, Text,
  TextInput, View, StyleSheet
} from "react-native";
import * as AuthSession from "expo-auth-session";
import * as SecureStore from "expo-secure-store";
import * as WebBrowser from "expo-web-browser";
import { hartApi, Me, SupportCase } from "./src/api";

WebBrowser.maybeCompleteAuthSession();

const ISSUER = process.env.EXPO_PUBLIC_OIDC_ISSUER ?? "";
const CLIENT_ID = process.env.EXPO_PUBLIC_OIDC_CLIENT_ID ?? "";
const REDIRECT_URI = AuthSession.makeRedirectUri({ scheme: "hart" });
const TOKEN_KEY = "hart.access_token";

export default function App() {
  const discovery = AuthSession.useAutoDiscovery(ISSUER);
  const [request, response, promptAsync] = AuthSession.useAuthRequest({
    clientId: CLIENT_ID,
    redirectUri: REDIRECT_URI,
    responseType: AuthSession.ResponseType.Code,
    scopes: ["openid", "profile"],
    usePKCE: true
  }, discovery);
  const [token, setToken] = useState<string | null>(null);
  const [profile, setProfile] = useState<Me | null>(null);
  const [cases, setCases] = useState<SupportCase[]>([]);
  const [loading, setLoading] = useState(false);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [category, setCategory] = useState("navigation");

  const configured = Boolean(ISSUER && CLIENT_ID && process.env.EXPO_PUBLIC_HART_API_URL);
  const roleLabel = useMemo(() => {
    if (!profile) return "Not authenticated";
    if (profile.roles.includes("admin")) return "Administrator";
    if (profile.roles.includes("coordinator")) return "Coordinator";
    if (profile.roles.includes("veteran")) return "Veteran";
    return "Registered user";
  }, [profile]);

  const loadWorkspace = useCallback(async (accessToken: string) => {
    setLoading(true);
    try {
      const me = await hartApi.me(accessToken);
      const rows = await hartApi.cases(accessToken);
      setProfile(me);
      setCases(rows);
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unable to load HART";
      Alert.alert("HART", message);
      if (message === "invalid_access_token") {
        await SecureStore.deleteItemAsync(TOKEN_KEY);
        setToken(null);
        setProfile(null);
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    SecureStore.getItemAsync(TOKEN_KEY).then(value => {
      if (value) setToken(value);
    }).catch(() => setToken(null));
  }, []);

  useEffect(() => {
    if (token) void loadWorkspace(token);
  }, [token, loadWorkspace]);

  useEffect(() => {
    if (response?.type !== "success" || !request?.codeVerifier || !discovery) return;
    const code = response.params.code;
    if (!code) return;
    let cancelled = false;
    AuthSession.exchangeCodeAsync({
      clientId: CLIENT_ID,
      code,
      redirectUri: REDIRECT_URI,
      extraParams: { code_verifier: request.codeVerifier }
    }, discovery).then(async result => {
      if (!result.accessToken || cancelled) return;
      await SecureStore.setItemAsync(TOKEN_KEY, result.accessToken);
      if (!cancelled) setToken(result.accessToken);
    }).catch(error => {
      Alert.alert("Sign-in failed", error instanceof Error ? error.message : "Token exchange failed");
    });
    return () => { cancelled = true; };
  }, [response, request, discovery]);

  const signOut = async () => {
    await SecureStore.deleteItemAsync(TOKEN_KEY);
    setToken(null);
    setProfile(null);
    setCases([]);
  };

  const createCase = async () => {
    if (!token || title.trim().length < 3) {
      Alert.alert("Validation", "Enter a title with at least three characters.");
      return;
    }
    setLoading(true);
    try {
      await hartApi.createCase(token, { title: title.trim(), description: description.trim(), category });
      setTitle("");
      setDescription("");
      await loadWorkspace(token);
    } catch (error) {
      Alert.alert("Unable to create request", error instanceof Error ? error.message : "Request failed");
    } finally {
      setLoading(false);
    }
  };

  if (!configured) {
    return <SafeAreaView style={styles.container}><Text style={styles.heading}>HART mobile</Text><Text>Configure EXPO_PUBLIC_OIDC_ISSUER, EXPO_PUBLIC_OIDC_CLIENT_ID and EXPO_PUBLIC_HART_API_URL. Authentication is disabled until configuration is complete.</Text></SafeAreaView>;
  }

  if (!token) {
    return <SafeAreaView style={styles.container}>
      <Text style={styles.heading}>HART</Text>
      <Text style={styles.subtitle}>Veteran support, recovery and reintegration</Text>
      <Text style={styles.body}>Sign in through the configured identity provider. HART does not collect or store passwords.</Text>
      <Button title="Sign in securely" disabled={!request || !discovery || loading} onPress={() => promptAsync()} />
    </SafeAreaView>;
  }

  return <SafeAreaView style={styles.container}>
    <ScrollView contentContainerStyle={styles.content}>
      <Text style={styles.heading}>HART</Text>
      <Text style={styles.subtitle}>{roleLabel}</Text>
      {loading ? <ActivityIndicator /> : null}
      <View style={styles.card}>
        <Text style={styles.section}>My workspace</Text>
        <Text style={styles.body}>Account: {profile?.subject ?? "Loading"}</Text>
        <Text style={styles.body}>Organization: {profile?.tenant_id ?? "Loading"}</Text>
        <Text style={styles.body}>Roles: {profile?.roles.join(", ") || "No roles assigned"}</Text>
      </View>
      <View style={styles.card}>
        <Text style={styles.section}>Support requests</Text>
        {cases.length === 0 ? <Text style={styles.body}>No requests are currently visible.</Text> : cases.map(item =>
          <View key={item.id} style={styles.caseRow}>
            <Text style={styles.caseTitle}>{item.title}</Text>
            <Text style={styles.body}>{item.category} · {item.status}</Text>
          </View>
        )}
      </View>
      <View style={styles.card}>
        <Text style={styles.section}>Create a support request</Text>
        <TextInput style={styles.input} placeholder="Request title" value={title} onChangeText={setTitle} maxLength={180} />
        <TextInput style={[styles.input, styles.multiline]} placeholder="Describe what support is needed" value={description} onChangeText={setDescription} multiline maxLength={5000} />
        <Text style={styles.body}>Category: navigation (initial mobile release)</Text>
        <Button title="Submit request" onPress={createCase} disabled={loading} />
      </View>
      <Button title="Sign out" color="#555" onPress={signOut} />
    </ScrollView>
  </SafeAreaView>;
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: "#f5f7fa", padding: 20, justifyContent: "center" },
  content: { paddingBottom: 32, gap: 14 },
  heading: { fontSize: 30, fontWeight: "700", color: "#14243a", marginBottom: 4 },
  subtitle: { fontSize: 17, color: "#41556e", marginBottom: 12 },
  body: { fontSize: 14, color: "#34465b", marginVertical: 4 },
  card: { backgroundColor: "#fff", borderRadius: 12, padding: 16, gap: 8 },
  section: { fontSize: 18, fontWeight: "600", color: "#172b45" },
  input: { borderWidth: 1, borderColor: "#cbd5e1", borderRadius: 8, padding: 12, backgroundColor: "#fff" },
  multiline: { minHeight: 90, textAlignVertical: "top" },
  caseRow: { borderTopWidth: 1, borderTopColor: "#e5eaf0", paddingTop: 10 },
  caseTitle: { fontWeight: "600", color: "#172b45" }
});
